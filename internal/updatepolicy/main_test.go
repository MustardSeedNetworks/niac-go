// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"os"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/securedirtest"
)

func TestMain(m *testing.M) { os.Exit(securedirtest.RunAdminOnly(m)) }
