package logging

import (
	"io"
	"os"
	"sync"

	"github.com/MustardSeedNetworks/niac-go/internal/logtail"
)

// ProcessLog is where this process's own log goes: standard error, until a
// service redirects it to a file. It also keeps the end of the log, for a
// support bundle. The zero value is ready to use.
type ProcessLog struct {
	tail logtail.Tail

	mu  sync.Mutex
	out io.Writer
}

func (l *ProcessLog) Write(p []byte) (int, error) {
	// The tail first: it cannot fail, and a closed standard error can.
	_, _ = l.tail.Write(p)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.out == nil {
		return os.Stderr.Write(p)
	}

	return l.out.Write(p)
}

// Bytes is the end of the log.
func (l *ProcessLog) Bytes() []byte { return l.tail.Bytes() }

// Redirect sends the log to out from now on.
func (l *ProcessLog) Redirect(out io.Writer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.out = out
}
