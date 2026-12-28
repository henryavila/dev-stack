//go:build !unix

package real

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// runProc não cria processo: sem grupo de processos, o limite não encerraria a
// árvore.
func runProc(context.Context, *exec.Cmd, time.Duration, bool) (int, error) {
	return 0, errors.New("rodar processo não é suportado neste sistema")
}
