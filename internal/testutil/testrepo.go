package testutil

import "testing"

func TempRepo(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}
