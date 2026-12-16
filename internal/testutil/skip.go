package testutil

import (
	"os"
	"testing"
)

// SkipOrFail skips locally when test infrastructure is not configured, but fails under CI
// (GitHub Actions sets CI=true) so a broken workflow cannot pass by silently skipping integration tests.
func SkipOrFail(t *testing.T, reason string) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Fatal(reason)
	}
	t.Skip(reason)
}
