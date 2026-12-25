// SPDX-License-Identifier: BUSL-1.1

package account_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// withoutSessionEpoch are the functions that change the administrator's account
// without naming a session, each with why. The credential store's other writes
// take a session's epoch.
func withoutSessionEpoch() map[string]string {
	return map[string]string{
		"setup.go:claimWithUpdateChoice":         "is setup on the host",
		"account.go:Setup":                       "is first-run setup",
		"account.go:Recover":                     "is the recovery",
		"passkey_recovery.go:RecoverWithPasskey": "is the recovery with a passkey",
		"passkeys.go:finishAssertion":            "records a sign-in",
	}
}

// TestAccountWritesCheckTheSession: a new write takes the session's epoch, or is
// listed above with why it does not. It looks at one function at a time, and
// knows the store by the names it has today.
func TestAccountWritesCheckTheSession(t *testing.T) {
	storeWrite := regexp.MustCompile(
		`(^|\.)(s|store|accounts?|cs)\.(Update|Claim|ResetPassword|UsePasskey|ClearSecondFactors)$`)
	listed, found := withoutSessionEpoch(), accountWriters(t, storeWrite)
	for name, at := range found {
		if _, ok := listed[name]; !ok {
			t.Errorf("%s: %s changes the account without a session's epoch", at, name)
		}
	}
	for name := range listed {
		if _, ok := found[name]; !ok {
			t.Errorf("%s is listed and no longer needs to be", name)
		}
	}
}

// accountWriters returns where each function calls a write that storeWrite matches,
// by its file and name.
func accountWriters(t *testing.T, storeWrite *regexp.Regexp) map[string]token.Position {
	t.Helper()
	found := map[string]token.Position{}
	fset := token.NewFileSet()
	visit := func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			name := filepath.Base(path)
			if fn, ok := decl.(*ast.FuncDecl); ok {
				name += ":" + fn.Name.Name
			}
			if at := firstCall(decl, storeWrite); at.IsValid() {
				found[name] = fset.Position(at)
			}
		}
		return nil
	}
	for _, dir := range []string{"../../../internal", "../../../cmd"} {
		if err := filepath.WalkDir(dir, visit); err != nil {
			t.Fatal(err)
		}
	}
	return found
}

// firstCall is the first call in decl of a function that name matches.
func firstCall(decl ast.Decl, name *regexp.Regexp) token.Pos {
	at := token.NoPos
	ast.Inspect(decl, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && !at.IsValid() && name.MatchString(types.ExprString(call.Fun)) {
			at = call.Pos()
		}
		return true
	})
	return at
}
