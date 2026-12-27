package daemon

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

const runtimeGenerationBytes = 16

func newRuntimeGeneration() (string, error) {
	var bytes [runtimeGenerationBytes]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("generate runtime identity: %w", err)
	}
	return hex.EncodeToString(bytes[:]), nil
}

func validRuntimeGeneration(generation string) bool {
	if len(generation) != hex.EncodedLen(runtimeGenerationBytes) {
		return false
	}
	for _, char := range generation {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}

// The manifest is the commit point: a session's snapshot must exist before the
// manifest names it, and before its inline configuration (see [sessionRun]).
func (d *Daemon) commitSimulationGeneration(sim *Simulation, recovering bool) error {
	if recovering || d.cfg.RecoveryPath == "" {
		return nil
	}
	return d.persistActiveSimulation(sim)
}
