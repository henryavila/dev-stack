package real

import "golang.org/x/sys/unix"

// flushInput joga fora a fila de entrada do terminal, como o getpass da libc.
func flushInput(fd int) error { return unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH) }
