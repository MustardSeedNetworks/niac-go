package sse

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
)

// logHandler is a slog.Handler that tees every record through the
// upstream handler AND broadcasts it on the SSE logs stream so the
// Protocol Debug Console page sees daemon logs in real time.
//
// The process builds it once, inside its redactor, with LogTee; daemons
// point it at their hub with SetLogHub. Rotating the hub instead of wrapping
// slog.Default again keeps the handler chain shallow no matter how many
// daemons the test suite spins up.
//
// The stack's own diagnostics go through internal/logging, which writes to
// its own io.Writer rather than slog, so they still do not appear here.
// (They used to go straight to os.Stdout; niac#1805 moved them onto that
// writer so `daemon --once` can keep stdout clean, which is a different
// problem from making them SSE-visible.) This captures everything that
// routes through slog.Default, which is most of the newer code.
type logHandler struct {
	next slog.Handler
	// hub is shared by every handler derived from this one, so a logger
	// derived via slog.With(...) follows SetLogHub instead of freezing the hub
	// it saw when it was derived.
	hub *atomic.Pointer[Hub]
}

// logHub is the hub the process tee broadcasts on: one per process, because
// the tee is the process logger's.
//
//nolint:gochecknoglobals // the process logger's tee target; see SetLogHub.
var logHub atomic.Pointer[Hub]

// LogTee returns the process tee in front of next, for the command to place
// inside its redactor (logsetup.Encoder's design) before slog.SetDefault.
// next must write to its sink directly, never through slog.Default: the
// standard log package routes through slog.Default, so a next that did would
// recurse on log.mu and deadlock the hub goroutine during shutdown.
func LogTee(next slog.Handler) slog.Handler {
	return newLogTee(&logHub, next)
}

func newLogTee(hub *atomic.Pointer[Hub], next slog.Handler) *logHandler {
	return &logHandler{next: next, hub: hub}
}

// SetLogHub points the process tee at hub; nil detaches it (daemon shutdown).
func SetLogHub(hub *Hub) {
	logHub.Store(hub)
}

func (h *logHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

// internalLogPrefix tags log lines emitted by the SSE subsystem
// itself ("[SSE] Client connected", "[SSE] Failed to marshal message",
// etc). These must NOT be teed back to the hub or we'd recurse —
// Broadcast emits no slog calls on the success path, but the hub's
// own register/unregister/broadcast log lines do, and they fire from
// inside the hub's goroutine. Filtering by message prefix is a tiny,
// inspection-friendly cycle-breaker.
const internalLogPrefix = "[SSE]"

func (h *logHandler) Handle(ctx context.Context, rec slog.Record) error {
	// Tee to the SSE hub first so a downstream handler error doesn't
	// silently drop the broadcast. Skip SSE-internal lines to break
	// the tee → BroadcastLog → hub-logs → tee → ... cycle.
	if hub := h.hub.Load(); hub != nil && !strings.HasPrefix(rec.Message, internalLogPrefix) {
		hub.BroadcastLog(levelString(rec.Level), formatRecord(rec))
	}
	return h.next.Handle(ctx, rec)
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &logHandler{next: h.next.WithAttrs(attrs), hub: h.hub}
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	return &logHandler{next: h.next.WithGroup(name), hub: h.hub}
}

func levelString(l slog.Level) string {
	switch {
	case l >= slog.LevelError:
		return "error"
	case l >= slog.LevelWarn:
		return "warn"
	case l >= slog.LevelInfo:
		return "info"
	default:
		return "debug"
	}
}

// formatRecord builds a "<msg> key1=v1 key2=v2" string from the record.
// Matches the shape the Debug Console UI already renders.
func formatRecord(rec slog.Record) string {
	if rec.NumAttrs() == 0 {
		return rec.Message
	}
	var b strings.Builder
	b.WriteString(rec.Message)
	rec.Attrs(func(a slog.Attr) bool {
		b.WriteByte(' ')
		b.WriteString(a.Key)
		b.WriteByte('=')
		b.WriteString(a.Value.String())
		return true
	})
	return b.String()
}
