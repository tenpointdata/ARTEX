//go:build unix

package server

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

// A UNIX socket in a run directory (a stale ssh ControlMaster socket) cannot be
// opened (ENXIO). The single-uid share walk skips it and shares the rest instead of
// failing start-up. Runs without root: the group is the test's own.
func TestShareWithExecGroupSkipsSocket(t *testing.T) {
	// A short path: sun_path holds about 104 bytes, and t.TempDir can be longer.
	base, err := os.MkdirTemp("", "sk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	run := filepath.Join(base, "main")
	if err := os.Mkdir(run, 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(run, "cm.sock"))
	if err != nil {
		t.Skipf("unix socket: %v", err)
	}
	defer ln.Close()
	after := filepath.Join(run, "z-after.txt")
	if err := os.WriteFile(after, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := shareWithExecGroup(run, os.Getgid()); err != nil {
		t.Fatalf("shareWithExecGroup with a socket: %v", err)
	}
	info, err := os.Stat(after)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o060 != 0o060 {
		t.Errorf("file after the socket not shared: mode %v", info.Mode())
	}
}
