package testkit

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// together roda fn em várias goroutines que partem juntas.
func together(fn func()) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fn()
		}()
	}
	close(start)
	wg.Wait()
}

// Os testes daqui provam o uso concorrente; a corrida só é certa de aparecer
// com go test -race.
func TestLockConcorrente(t *testing.T) {
	l := NewLock()
	var got atomic.Int32
	together(func() {
		if _, err := l.TryAcquire(context.Background(), domain.CommandInstall); err == nil {
			got.Add(1)
		}
	})
	if n := got.Load(); n != 1 {
		t.Errorf("%d goroutines receberam a trava, quer 1", n)
	}
}

func TestReleaseConcorrente(t *testing.T) {
	lease, err := NewLock().TryAcquire(context.Background(), domain.CommandInstall)
	if err != nil {
		t.Fatalf("TryAcquire: %v", err)
	}
	var got atomic.Int32
	together(func() {
		if lease.Release() == nil {
			got.Add(1)
		}
	})
	if n := got.Load(); n != 1 {
		t.Errorf("%d Release deram certo, quer 1", n)
	}
}

func TestExecConcorrente(t *testing.T) {
	steps := make([]Step, 32)
	for i := range steps {
		steps[i] = Step{Call: call("ls")}
	}
	e := NewExec(steps)
	together(func() {
		if _, err := e.Run(context.Background(), call("ls")); err != nil {
			t.Errorf("Run: %v", err)
		}
		e.Rest()
	})
	if rest := e.Rest(); len(rest) != 0 {
		t.Errorf("sobram %d passos", len(rest))
	}
}

func TestClockConcorrente(t *testing.T) {
	c := NewClock(time.Time{})
	together(func() {
		c.Advance(time.Second)
		c.Now()
	})
	if got, want := c.Now(), (time.Time{}).Add(32*time.Second); !got.Equal(want) {
		t.Errorf("Now = %v, quer %v", got, want)
	}
}

func TestFSConcorrente(t *testing.T) {
	f := NewFS()
	var removed atomic.Int32
	if err := f.WriteFile("b", []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	together(func() {
		if err := f.MkdirAll("d", 0o700); err != nil {
			t.Errorf("MkdirAll: %v", err)
		}
		if err := f.WriteFile("d/a", []byte("x"), 0o600); err != nil {
			t.Errorf("WriteFile: %v", err)
		}
		_, statErr := f.Stat("d/a")
		_, readErr := f.ReadFile("d/a")
		_, dirErr := f.ReadDir("d")
		if statErr != nil || readErr != nil || dirErr != nil {
			t.Errorf("leitura: %v, %v, %v", statErr, readErr, dirErr)
		}
		// Só uma goroutine acha o arquivo; para as outras, ele já saiu.
		if f.Remove("b") == nil {
			removed.Add(1)
		}
		f.snapshot()
	})
	if n := removed.Load(); n != 1 {
		t.Errorf("%d remoções deram certo, quer 1", n)
	}
}

// TestPlatformConcorrente usa todos os métodos ao mesmo tempo. O nginx fica de
// pé, porque o WriteSite precisa dele: quem para é o redis.
func TestPlatformConcorrente(t *testing.T) {
	cert, _ := testCert(t)
	ctx, p := context.Background(), platformUp(t)
	must(t, p.InstallService(ctx, "redis"))
	all := failing(cert)
	all["RemoveService"] = func(c context.Context, p *Platform) error { return p.RemoveService(c, "redis") }
	boom := errors.New("quebrou")
	p.Fail("RemoveSite", boom)
	var failed atomic.Int32
	together(func() {
		for name, call := range all {
			err := call(ctx, p)
			if name == "RemoveSite" && errors.Is(err, boom) {
				failed.Add(1)
			} else if err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		if _, err := p.ReadOnly().Hosts(ctx); err != nil {
			t.Errorf("Hosts: %v", err)
		}
		p.snapshot()
	})
	if n := failed.Load(); n != 1 {
		t.Errorf("o Fail valeu %d vezes, quer 1", n)
	}
	// Fail também é chamado de várias goroutines; o que vale é o último.
	together(func() { p.Fail("Hosts", boom) })
	if _, err := p.Hosts(ctx); !errors.Is(err, boom) {
		t.Errorf("Hosts = %v, quer o erro do Fail", err)
	}
}
