//go:build unix

package real

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"sync/atomic"
	"syscall"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// fileLock trava com flock o arquivo em path, que guarda o nome do comando
// dono (ADR 0026, item 3). O arquivo nunca é apagado: quem o abriu antes e quem
// o criasse de novo travariam arquivos diferentes.
type fileLock struct {
	path string
}

// NewLock devolve a trava sobre o arquivo path. A pasta dele tem de existir.
func NewLock(path string) host.Lock {
	return fileLock{path: path}
}

// TryAcquire não espera: ocupada, devolve *host.BusyError com o dono. O Holder
// fica vazio quando o arquivo não traz um comando válido, porque o dono grava o
// nome depois de travar. Nesse intervalo, o nome lido também pode ser o de um
// dono anterior que morreu sem soltar.
func (l fileLock) TryAcquire(ctx context.Context, holder domain.Command) (host.Lease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// O flock é do arquivo aberto: um filho que herdasse o descritor seguraria a
	// trava depois da morte do dono. O os.OpenFile já põe O_CLOEXEC; ele está
	// escrito porque a trava depende dele.
	file, err := os.OpenFile(l.path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		defer func() { _ = file.Close() }()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, &host.BusyError{Holder: readHolder(file)}
		}
		return nil, &fs.PathError{Op: "flock", Path: l.path, Err: err}
	}
	lease := &fileLease{file: file}
	if err := lease.sign(holder); err != nil {
		return nil, errors.Join(err, lease.Release())
	}
	return lease, nil
}

// readHolder lê o nome do dono; vazio quando não é um comando válido.
func readHolder(file *os.File) domain.Command {
	buf := make([]byte, 64) // maior que todo comando: nome cortado aqui não é válido
	n, _ := file.ReadAt(buf, 0)
	if holder := domain.Command(buf[:n]); holder.Valid() {
		return holder
	}
	var unknown domain.Command
	return unknown
}

// fileLease é a trava tomada. Quem a recebe tem de guardá-la até o Release: sem
// referência a ela, o coletor de lixo fecharia o arquivo e soltaria a trava.
type fileLease struct {
	file     *os.File
	released atomic.Bool
}

// sign grava o dono e fecha a permissão de um arquivo que já existia.
func (l *fileLease) sign(holder domain.Command) error {
	if err := l.file.Truncate(0); err != nil {
		return err
	}
	if err := l.file.Chmod(0o600); err != nil {
		return err
	}
	_, err := l.file.WriteAt([]byte(holder), 0)
	return err
}

// Release esvazia o arquivo e solta a trava. A segunda chamada é fs.ErrClosed e
// não toca no arquivo, que já pode ser de outro dono. Com erro, a trava também
// foi solta: o arquivo é fechado em todo caso.
func (l *fileLease) Release() error {
	if !l.released.CompareAndSwap(false, true) {
		return fs.ErrClosed
	}
	// Só fechar não basta: um fork que ainda não fez o exec tem uma cópia do
	// descritor. O LOCK_UN solta a trava em todas.
	return errors.Join(
		l.file.Truncate(0),
		syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN),
		l.file.Close(),
	)
}
