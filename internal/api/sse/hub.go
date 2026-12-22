// Package sse implements the server-sent-events hub that fans simulation
// events (packets, daemon stats, log lines) out to connected HTTP clients,
// each subscribed to a Stream subset, over long-lived unbuffered channels.
package sse

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
)

// Hub manages connected SSE clients and dispatches broadcasts to
// the right per-stream subset. The hub owns a Run goroutine that
// serialises register / unregister / broadcast events through unbuffered
// channels, which keeps the per-stream client map race-free without
// requiring callers to hold a lock.
//
// Lifecycle:
//   - NewHub() builds the hub. Call Run() in a goroutine.
//   - HTTP handlers send on hub.register / hub.unregister.
//   - Producers (packet observer, future log tee) call
//     BroadcastCapture / BroadcastLog.
//   - Stop() closes stopChan; Run drains and unregisters every client.

// NewHub creates a new SSE hub with the given configuration. Zero
// values in cfg are replaced by defaults from Config.withDefaults.
func NewHub(cfg Config) *Hub {
	cfg = cfg.withDefaults()
	hub := &Hub{
		clients:      make(map[Stream]map[*Client]bool),
		broadcast:    make(chan *streamMessage, cfg.BufferSize),
		register:     make(chan *Client),
		unregister:   make(chan *Client),
		rateLimiters: make(map[Stream]*rateLimiter),
		stopChan:     make(chan struct{}),
		config:       cfg,
	}

	// Initialize per-stream structures
	for _, stream := range []Stream{StreamPackets, StreamLogs} {
		hub.clients[stream] = make(map[*Client]bool)
		hub.rateLimiters[stream] = newSSERateLimiter(int64(cfg.MaxMsgPerSec))
	}

	return hub
}

// Run starts the hub's main event loop. Blocks until Stop is called.
// Run on its own goroutine — typically launched once at daemon startup.
func (h *Hub) Run() {
	h.running.Store(true)
	defer h.running.Store(false)

	for {
		select {
		case client := <-h.register:
			h.registerClient(client)

		case client := <-h.unregister:
			h.unregisterClient(client)

		case msg := <-h.broadcast:
			h.broadcastMessage(msg)

		case <-h.stopChan:
			h.closeAllClients()

			return
		}
	}
}

// Stop gracefully shuts down the hub. Safe to call multiple times.
func (h *Hub) Stop() {
	h.stopOnce.Do(func() {
		close(h.stopChan)
	})
}

func (h *Hub) registerClient(client *Client) {
	// Collect log intent under the lock; emit AFTER releasing it.
	// Holding h.mu while calling into slog risks deadlocking the hub
	// goroutine — slog's default-handler chain ends at the stdlib
	// log.Logger.Output, which has its own global mutex. If anything
	// else in the process is contending on that mutex, the hub
	// goroutine pins h.mu until log's mutex clears, which in turn
	// prevents broadcastMessage (RLock on h.mu) from making progress.
	var logEvent func()
	h.mu.Lock()
	streamClients := h.clients[client.stream]
	switch {
	case len(streamClients) >= h.config.MaxClients:
		client.closed.Store(true)
		close(client.send)
		maxClients := h.config.MaxClients
		logEvent = func() {
			slog.Default().Warn(
				"[SSE] Rejecting client for stream: max clients reached",
				"stream", client.stream,
				"maxClients", maxClients,
			)
		}
	default:
		streamClients[client] = true
		total := len(streamClients)
		logEvent = func() {
			slog.Default().Info(
				"[SSE] Client connected to stream",
				"stream", client.stream,
				"clientIP", client.clientIP,
				"total", total,
			)
		}
	}
	h.mu.Unlock()
	logEvent()
}

func (h *Hub) unregisterClient(client *Client) {
	var logEvent func()
	h.mu.Lock()
	streamClients := h.clients[client.stream]
	if _, ok := streamClients[client]; ok {
		delete(streamClients, client)

		if !client.closed.Load() {
			client.closed.Store(true)
			close(client.send)
		}
		remaining := len(streamClients)
		logEvent = func() {
			slog.Default().Info(
				"[SSE] Client disconnected from stream",
				"stream", client.stream,
				"remaining", remaining,
			)
		}
	}
	h.mu.Unlock()
	if logEvent != nil {
		logEvent()
	}
}

func (h *Hub) broadcastMessage(msg *streamMessage) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	rateLimiter := h.rateLimiters[msg.stream]
	if rateLimiter != nil && !rateLimiter.allow() {
		return // Rate limit exceeded
	}

	streamClients := h.clients[msg.stream]
	for client := range streamClients {
		if client.closed.Load() {
			continue
		}
		if client.scope != msg.scope {
			continue
		}

		data := msg.data
		if client.readOnly {
			data = msg.masked
		}
		if data == nil {
			continue
		}

		select {
		case client.send <- data:
		default:
			// Buffer full, drop message
		}
	}
}

func (h *Hub) closeAllClients() {
	h.mu.Lock()
	for stream, clients := range h.clients {
		for client := range clients {
			if !client.closed.Load() {
				client.closed.Store(true)
				close(client.send)
			}
		}

		h.clients[stream] = make(map[*Client]bool)
	}
	h.mu.Unlock()

	// Log AFTER releasing the hub lock — see registerClient for the
	// reasoning. Particularly important here because this fires on
	// shutdown, where the stdlib log mutex is most contended (the
	// test runner / panic handler also wants it).
	slog.Default().Info("[SSE] All clients disconnected")
}

// SetMask sets how messages are masked for read-only clients. Until it is set
// they are sent nothing.
func (h *Hub) SetMask(mask Mask) { h.mask.Store(&mask) }

// readOnlyMask is the mask to build the read-only form of a message with, or
// nil when no read-only client of stream is there to receive it.
func (h *Hub) readOnlyMask(stream Stream) *Mask {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for client := range h.clients[stream] {
		if client.readOnly {
			return h.mask.Load()
		}
	}

	return nil
}

// send sends data to the clients of a stream that follow scope, and masked
// (nil for nothing) to the read-only ones. Messages are dropped if either the
// broadcast channel or the per-stream rate limiter is saturated — the hub
// favours liveness over delivery guarantees, since SSE clients auto-reconnect
// and can refetch state.
func (h *Hub) send(stream Stream, scope string, data, masked any) {
	if !h.running.Load() {
		return
	}

	msg := &streamMessage{stream: stream, scope: scope}
	eventID := h.eventID.Add(1)
	msg.data = encodeEvent(eventID, data)
	if masked != nil {
		msg.masked = encodeEvent(eventID, masked)
	}
	if msg.data == nil {
		return
	}

	select {
	case h.broadcast <- msg:
	default:
		// Broadcast channel full
	}
}

// encodeEvent is data as one SSE event: "id: N\ndata: {json}\n\n".
func encodeEvent(eventID uint64, data any) []byte {
	jsonData, err := json.Marshal(data)
	if err != nil {
		slog.Default().Error("[SSE] Failed to marshal message", "error", err)

		return nil
	}

	return fmt.Appendf(nil, "id: %d\ndata: %s\n\n", eventID, jsonData)
}

// packetEvent wraps a packet in its wire envelope, or is nil for no packet.
func packetEvent(packet map[string]any, at time.Time) any {
	if packet == nil {
		return nil
	}

	return PacketEvent{Type: "packet", Data: packet, Timestamp: at}
}

// sendPacket sends a packet to the clients following sessionID ("" for the
// unscoped stream), and masked to the read-only ones.
func (h *Hub) sendPacket(sessionID string, packet, masked map[string]any) {
	now := time.Now().UTC()
	h.send(StreamPackets, sessionID, packetEvent(packet, now), packetEvent(masked, now))
}

// BroadcastLog sends a log message to all log stream subscribers.
func (h *Hub) BroadcastLog(level, message string) {
	now := time.Now().UTC()
	event := func(text string) any {
		return map[string]any{"type": "log", "level": level, "message": text, "timestamp": now}
	}
	var masked any
	if mask := h.readOnlyMask(StreamLogs); mask != nil {
		masked = event(mask.Text(message))
	}
	h.send(StreamLogs, "", event(message), masked)
}

// ClientCount returns the number of clients for a stream.
func (h *Hub) ClientCount(stream Stream) int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clients[stream])
}

// TotalClientCount returns total connected clients across every stream.
func (h *Hub) TotalClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	total := 0
	for _, clients := range h.clients {
		total += len(clients)
	}

	return total
}
