//go:build unix && !linux

package real

import "golang.org/x/sys/unix"

// flushInput joga fora a fila de entrada do terminal. O TCIFLUSH vale o FREAD
// que o TIOCFLUSH espera.
func flushInput(fd int) error { return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, unix.TCIFLUSH) }
