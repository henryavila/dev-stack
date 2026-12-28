package testkit

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

func TestLock(t *testing.T) {
	var l host.Lock = NewLock()
	ctx := context.Background()
	first, err := l.TryAcquire(ctx, domain.CommandInstall)
	if err != nil {
		t.Fatalf("primeiro: %v", err)
	}
	second, err := l.TryAcquire(ctx, domain.CommandProjectAdd)
	var busy *host.BusyError
	if !errors.As(err, &busy) || busy.Holder != domain.CommandInstall || second != nil {
		t.Fatalf("segundo = %v, %v, quer BusyError do dono", second, err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	third, err := l.TryAcquire(ctx, domain.CommandProjectAdd)
	if err != nil {
		t.Fatalf("depois do Release: %v", err)
	}
	// Soltar de novo a trava velha é erro e não solta a do novo dono.
	if err := first.Release(); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("segundo Release = %v, quer fs.ErrClosed", err)
	}
	if _, err := l.TryAcquire(ctx, domain.CommandInstall); !errors.As(err, &busy) || busy.Holder != domain.CommandProjectAdd {
		t.Errorf("= %v, quer BusyError de %q", err, domain.CommandProjectAdd)
	}
	if err := third.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
}

func TestLockCancelado(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l := NewLock()
	if _, err := l.TryAcquire(ctx, domain.CommandInstall); !errors.Is(err, context.Canceled) {
		t.Errorf("erro = %v, quer context.Canceled", err)
	}
	if _, err := l.TryAcquire(context.Background(), domain.CommandInstall); err != nil {
		t.Errorf("a chamada cancelada ficou com a trava: %v", err)
	}
}
