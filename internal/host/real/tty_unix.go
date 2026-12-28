//go:build unix

package real

import (
	"context"
	"errors"
	"fmt"
	"io"

	"golang.org/x/sys/unix"
)

func nonblock(fd int) error { return unix.SetNonblock(fd, true) }

// readByte lê um byte sem esperar; falso é que não havia o que ler.
func readByte(fd int, b []byte) (bool, error) {
	n, err := unix.Read(fd, b)
	switch {
	case errors.Is(err, unix.EAGAIN), errors.Is(err, unix.EINTR):
		return false, nil
	case err != nil:
		return false, err
	case n == 0:
		return false, io.EOF
	}
	return true, nil
}

// waitInput espera o que ler em fd. É select porque o poll do macOS não serve a /dev/tty.
func waitInput(ctx context.Context, fd int) error {
	for fd < unix.FD_SETSIZE {
		if err := ctx.Err(); err != nil {
			return err
		}
		var set unix.FdSet
		set.Set(fd)
		// 50 ms: de quanto em quanto a espera olha o contexto.
		n, err := unix.Select(fd+1, &set, nil, nil, &unix.Timeval{Usec: 50_000})
		if n > 0 {
			return nil
		}
		if err != nil && !errors.Is(err, unix.EINTR) {
			return fmt.Errorf("esperar o terminal: %w", err)
		}
	}
	return fmt.Errorf("descritor %d grande demais para o select", fd)
}
