//go:build unix

package real

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

func acquire(t *testing.T, l host.Lock) *fileLease {
	t.Helper()
	lease, err := l.TryAcquire(context.Background(), domain.CommandInstall)
	if err != nil {
		t.Fatal(err)
	}
	return lease.(*fileLease)
}

// TestReleaseComCopiaDoDescritor prova que o Release solta a trava mesmo com
// uma cópia do descritor aberta, como a de um fork que ainda não fez o exec.
func TestReleaseComCopiaDoDescritor(t *testing.T) {
	l := NewLock(filepath.Join(t.TempDir(), "lock"))
	lease := acquire(t, l)
	dup, err := syscall.Dup(int(lease.file.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(dup) }()
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
	if err := acquire(t, l).Release(); err != nil {
		t.Error(err)
	}
}

// TestReleaseDescritorReaproveitado prova que o segundo Release não alcança o
// novo dono quando o descritor dele tem o mesmo número do velho. Sem
// t.Parallel: outro teste poderia pegar o número.
func TestReleaseDescritorReaproveitado(t *testing.T) {
	l := NewLock(filepath.Join(t.TempDir(), "lock"))
	old := acquire(t, l)
	number := old.file.Fd()
	if err := old.Release(); err != nil {
		t.Fatal(err)
	}
	lease := acquire(t, l)
	if got := lease.file.Fd(); got != number {
		t.Fatalf("descritor %d, quer o %d de volta: o teste não prova nada", got, number)
	}
	if err := old.Release(); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("segundo Release = %v, quer fs.ErrClosed", err)
	}
	var busy *host.BusyError
	if _, err := l.TryAcquire(context.Background(), domain.CommandCheck); !errors.As(err, &busy) || busy.Holder != domain.CommandInstall {
		t.Errorf("= %v, quer BusyError de %q", err, domain.CommandInstall)
	}
	if err := lease.Release(); err != nil {
		t.Error(err)
	}
}

// TestReleaseAtrasado põe um Release no meio de outro, que já soltou a trava e
// ainda não fechou o arquivo: o atrasado não apaga o nome do novo dono.
func TestReleaseAtrasado(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	old := acquire(t, NewLock(path))
	old.released.Store(true)
	if err := syscall.Flock(int(old.file.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	lease := acquire(t, NewLock(path))
	if err := old.Release(); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("Release atrasado = %v, quer fs.ErrClosed", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(domain.CommandInstall) {
		t.Errorf("arquivo = %q, %v; quer o nome do dono", data, err)
	}
	if err := errors.Join(lease.Release(), old.file.Close()); err != nil {
		t.Error(err)
	}
}

// TestPerdedorFechaODescritor prova que quem perde a disputa não deixa o
// arquivo aberto: o menor descritor livre é o mesmo antes e depois. Sem
// t.Parallel: outro teste poderia pegar o número.
func TestPerdedorFechaODescritor(t *testing.T) {
	l := NewLock(filepath.Join(t.TempDir(), "lock"))
	lease := acquire(t, l)
	defer func() { _ = lease.Release() }()
	lowest := func() int {
		t.Helper()
		fd, err := syscall.Dup(int(lease.file.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Close(fd); err != nil {
			t.Fatal(err)
		}
		return fd
	}
	before := lowest()
	var busy *host.BusyError
	if _, err := l.TryAcquire(context.Background(), domain.CommandCheck); !errors.As(err, &busy) {
		t.Fatalf("erro = %v, quer BusyError", err)
	}
	if after := lowest(); after != before {
		t.Errorf("menor descritor livre = %d, quer %d: o perdedor não fechou o arquivo", after, before)
	}
}
