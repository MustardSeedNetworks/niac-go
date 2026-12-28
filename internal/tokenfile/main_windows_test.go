package tokenfile_test

import (
	"os"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir/securedirtest"
)

// A token file is only read from a folder that no other account can change.
func TestMain(m *testing.M) { os.Exit(securedirtest.RunAdminOnly(m)) }
