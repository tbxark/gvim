package terminal

import (
	"bytes"

	"golang.org/x/sys/unix"
)

// procName reads the process's command name from the kernel with the
// kern.proc.pid sysctl: macOS has no /proc, and this spares the foreground poll a
// ps spawn every second. The name is the kernel's p_comm, cut to MAXCOMLEN (16)
// bytes, like Linux's /proc comm. A process that is gone reads "".
func procName(pid int) string {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return ""
	}
	comm := kp.Proc.P_comm[:]
	if i := bytes.IndexByte(comm, 0); i >= 0 {
		comm = comm[:i]
	}
	return string(comm)
}
