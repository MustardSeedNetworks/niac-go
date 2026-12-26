package snmp

import "github.com/MustardSeedNetworks/niac-go/internal/logging"

// LeftOut is the rows of a walk that a device can't answer with.
type LeftOut struct {
	Rows int `json:"rows"`
	// Line and Object are the first of them. Object is empty where the line
	// names none.
	Line   int    `json:"line"`
	Object string `json:"object,omitempty"`
}

func (l *LeftOut) note(line int, object string, reason error) {
	logging.Debugf("Warning: line %d: %v", line, reason)
	if l.Rows == 0 {
		l.Line, l.Object = line, object
	}
	l.Rows++
}

// warn reports once per walk: one can lose tens of thousands of rows.
func (l *LeftOut) warn(total int) {
	if l.Rows > 0 {
		logging.Warningf(
			"walk file: %d of %d rows left out because they can't be read, the first at line %d (%s). "+
				"Check the walk, or take it again with `snmpwalk -On`",
			l.Rows, total, l.Line, l.Object,
		)
	}
}

// Add counts what another walk lost, and keeps the first example.
func (l *LeftOut) Add(other LeftOut) {
	if l.Rows == 0 {
		*l = other
		return
	}
	l.Rows += other.Rows
}

// LeftOut is the rows of the agent's walks that it can't answer with.
func (a *Agent) LeftOut() LeftOut {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.leftOut
}
