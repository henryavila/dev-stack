//go:build unix

package real_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func mustLock(t *testing.T, l host.Lock, holder domain.Command) host.Lease {
	t.Helper()
	lease, err := l.TryAcquire(context.Background(), holder)
	if err != nil {
		t.Fatalf("TryAcquire(%q): %v", holder, err)
	}
	return lease
}

func mustRelease(t *testing.T, lease host.Lease) {
	t.Helper()
	if err := lease.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
}

// wantBusy confere que a trava está ocupada e quem o erro diz que é o dono.
func wantBusy(t *testing.T, l host.Lock, holder domain.Command) {
	t.Helper()
	lease, err := l.TryAcquire(context.Background(), domain.CommandCheck)
	var busy *host.BusyError
	if !errors.As(err, &busy) || busy.Holder != holder || lease != nil {
		t.Errorf("= %v, %v; quer BusyError de %q", lease, err, holder)
	}
}

// TestLockContrato roda a mesma tabela contra o fake e o real (ADR 0026).
func TestLockContrato(t *testing.T) {
	locks := map[string]func(t *testing.T) host.Lock{
		"testkit": func(*testing.T) host.Lock { return testkit.NewLock() },
		"real":    func(t *testing.T) host.Lock { return real.NewLock(filepath.Join(t.TempDir(), "lock")) },
	}
	cases := map[string]func(t *testing.T, l host.Lock){
		"ocupada":             caseLockOcupada,
		"segundo_release":     caseLockSegundoRelease,
		"cancelado":           caseLockCancelado,
		"um_ganha":            caseLockUmGanha,
		"release_concorrente": caseLockReleaseConcorrente,
	}
	for impl, newLock := range locks {
		for name, run := range cases {
			t.Run(impl+"/"+name, func(t *testing.T) { run(t, newLock(t)) })
		}
	}
}

func caseLockOcupada(t *testing.T, l host.Lock) {
	lease := mustLock(t, l, domain.CommandInstall)
	wantBusy(t, l, domain.CommandInstall)
	wantBusy(t, l, domain.CommandInstall) // quem perdeu não soltou a trava do dono
	mustRelease(t, lease)
	lease = mustLock(t, l, domain.CommandProjectAdd)
	wantBusy(t, l, domain.CommandProjectAdd)
	mustRelease(t, lease)
}

func caseLockSegundoRelease(t *testing.T, l host.Lock) {
	old := mustLock(t, l, domain.CommandInstall)
	mustRelease(t, old)
	if err := old.Release(); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("segundo Release = %v, quer fs.ErrClosed", err)
	}
	lease := mustLock(t, l, domain.CommandProjectAdd)
	if err := old.Release(); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("Release velho com dono novo = %v, quer fs.ErrClosed", err)
	}
	wantBusy(t, l, domain.CommandProjectAdd)
	mustRelease(t, lease)
}

func caseLockCancelado(t *testing.T, l host.Lock) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if lease, err := l.TryAcquire(ctx, domain.CommandInstall); !errors.Is(err, context.Canceled) || lease != nil {
		t.Errorf("= %v, %v; quer context.Canceled", lease, err)
	}
	lease := mustLock(t, l, domain.CommandInstall)
	// Cancelado vence ocupado.
	if _, err := l.TryAcquire(ctx, domain.CommandInstall); !errors.Is(err, context.Canceled) {
		t.Errorf("ocupada = %v, quer context.Canceled", err)
	}
	mustRelease(t, lease)
}

// caseLockUmGanha disputa a trava de muitas goroutines: uma só ganha, e as
// outras recebem BusyError com o dono certo ou desconhecido.
func caseLockUmGanha(t *testing.T, l host.Lock) {
	var unknown domain.Command
	for range 20 {
		var mu sync.Mutex
		var won []host.Lease
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				lease, err := l.TryAcquire(context.Background(), domain.CommandInstall)
				var busy *host.BusyError
				if err == nil {
					mu.Lock()
					won = append(won, lease)
					mu.Unlock()
				} else if !errors.As(err, &busy) || (busy.Holder != unknown && busy.Holder != domain.CommandInstall) {
					t.Errorf("erro = %v, quer BusyError", err)
				}
			})
		}
		wg.Wait()
		if len(won) != 1 {
			t.Fatalf("%d ganharam a trava, quer 1", len(won))
		}
		mustRelease(t, won[0])
	}
}

// caseLockReleaseConcorrente solta a mesma trava de várias goroutines enquanto
// outro dono a toma: um Release atrasado não apaga o nome dele nem a solta.
func caseLockReleaseConcorrente(t *testing.T, l host.Lock) {
	for range 200 {
		old := mustLock(t, l, domain.CommandInstall)
		var mu sync.Mutex
		released := 0
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				err := old.Release()
				if err != nil && !errors.Is(err, fs.ErrClosed) {
					t.Errorf("Release = %v, quer nil ou fs.ErrClosed", err)
				}
				if err == nil {
					mu.Lock()
					released++
					mu.Unlock()
				}
			})
		}
		var lease host.Lease
		for lease == nil {
			lease, _ = l.TryAcquire(context.Background(), domain.CommandProjectAdd)
		}
		wg.Wait()
		if released != 1 {
			t.Errorf("%d Release deram certo, quer 1", released)
		}
		wantBusy(t, l, domain.CommandProjectAdd)
		mustRelease(t, lease)
		if t.Failed() {
			return
		}
	}
}

// TestLockArquivo confere o arquivo na vida da trava: o que já existia, com
// permissão aberta e um nome mais longo, é reusado, e nunca apagado.
func TestLockArquivo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	if err := os.WriteFile(path, []byte("project add e mais"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	check := func(step, want string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Errorf("%s: conteúdo = %q, %v; quer %q", step, data, err, want)
		}
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !os.SameFile(before, info) || info.Mode() != 0o600 {
			t.Errorf("%s: modo %v, mesmo arquivo = %v; quer 0600 e o mesmo", step, info.Mode(), os.SameFile(before, info))
		}
	}
	lease := mustLock(t, real.NewLock(path), domain.CommandInstall)
	check("travada", string(domain.CommandInstall))
	wantBusy(t, real.NewLock(path), domain.CommandInstall) // outra porta, mesmo arquivo
	check("depois de quem perdeu", string(domain.CommandInstall))
	mustRelease(t, lease)
	check("solta", "")
}

// TestLockCriaFechado prova que o arquivo novo nasce 0600.
func TestLockCriaFechado(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	lease := mustLock(t, real.NewLock(path), domain.CommandInstall)
	defer mustRelease(t, lease)
	if info, err := os.Lstat(path); err != nil || info.Mode() != 0o600 {
		t.Errorf("= %v, %v; quer 0600", info, err)
	}
}

// TestLockDonoIlegivel troca o nome gravado enquanto a trava está tomada: quem
// perde pode ler o arquivo no meio da escrita do dono.
func TestLockDonoIlegivel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	l := real.NewLock(path)
	lease := mustLock(t, l, domain.CommandInstall)
	defer mustRelease(t, lease)
	var unknown domain.Command
	cases := []struct {
		name, content string
		want          domain.Command
	}{
		{"vazio", "", unknown},
		{"cortado", "project", unknown},
		{"lixo", "\x00\xff\x1b[31m", unknown},
		{"enorme", strings.Repeat("install", 1<<16), unknown},
		{"dono_anterior", string(domain.CommandProjectAdd), domain.CommandProjectAdd},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(c.content), 0o600); err != nil {
				t.Fatal(err)
			}
			wantBusy(t, l, c.want)
		})
	}
}

// TestLockCaminhoRuim prova que um caminho que não serve é erro, não trava
// ocupada, e que nada é criado nem mudado.
func TestLockCaminhoRuim(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	const kept = "conteúdo do alvo"
	if err := errors.Join(
		os.WriteFile(at("alvo"), []byte(kept), 0o644),
		os.Symlink(at("alvo"), at("link")),
		os.Symlink(at("nao_existe"), at("link_solto")),
		os.Mkdir(at("pasta"), 0o755),
		syscall.Mkfifo(at("fifo"), 0o644),
	); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, path string
		want       error // nil: qualquer erro que não seja BusyError
	}{
		{"link", at("link"), syscall.ELOOP},
		{"link_solto", at("link_solto"), syscall.ELOOP},
		{"pasta", at("pasta"), syscall.EISDIR},
		{"fifo", at("fifo"), nil},
		{"sem_pasta", at("ausente/lock"), fs.ErrNotExist},
		{"vazio", "", fs.ErrNotExist},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// A segunda tentativa acusa a trava que a primeira não soltou: no
			// fifo, a falha é da gravação do dono, já com a trava tomada.
			for range 2 {
				lease, err := real.NewLock(c.path).TryAcquire(context.Background(), domain.CommandInstall)
				var busy *host.BusyError
				if err == nil || lease != nil || errors.As(err, &busy) || (c.want != nil && !errors.Is(err, c.want)) {
					t.Errorf("= %v, %v; quer %v", lease, err, c.want)
				}
			}
		})
	}
	missing(t, at("nao_existe"))
	missing(t, at("ausente"))
	data, err := os.ReadFile(at("alvo"))
	info, statErr := os.Stat(at("alvo"))
	if err != nil || statErr != nil || string(data) != kept || info.Mode() != 0o644 {
		t.Errorf("o alvo do link mudou: %q, %v, %v, %v", data, info, err, statErr)
	}
}
