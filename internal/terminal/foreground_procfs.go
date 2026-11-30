//go:build unix && !darwin

package terminal

import (
	"io"
	"os"
	"strconv"
	"strings"
)

// procName reads /proc/<pid>/comm, bounded and without spawning anything. It is ""
// where there is no /proc (the BSDs), and the caller falls back to ps.
func procName(pid int) string {
	f, err := os.Open("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxForegroundProcessBytes))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
