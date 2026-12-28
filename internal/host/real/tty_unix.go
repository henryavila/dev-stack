//go:build unix

package real

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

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
