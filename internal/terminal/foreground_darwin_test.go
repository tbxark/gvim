package terminal

import (
	"os"
	"path/filepath"
	"testing"
)

// TestProcNameReadsTheKernelName: on macOS the process name comes from the
// kern.proc.pid sysctl (no ps spawn): this test binary's own name, cut to
// MAXCOMLEN bytes, and "" for a process that does not exist.
func TestProcNameReadsTheKernelName(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Base(exe)
	if len(want) > 16 {
		want = want[:16]
	}
	if got := procName(os.Getpid()); got != want {
		t.Fatalf("procName(self) = %q, want %q", got, want)
	}
	if got := procName(1 << 30); got != "" {
		t.Fatalf("procName(no such pid) = %q, want \"\"", got)
	}
}
