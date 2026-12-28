package linux

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

// unread é o disco em que ler um arquivo é recusado.
type unread struct {
	host.FS
	name string
}

func (u unread) ReadFile(name string) ([]byte, error) {
	if name == u.name {
		return nil, fs.ErrPermission
	}
	return u.FS.ReadFile(name)
}

const (
	worker   = "nginx: worker process"
	leaving  = "nginx: worker process is shutting down"
	children = "/proc/10/task/10/children"
)

func cmdline(pid string) string { return "/proc/" + pid + "/cmdline" }

// workers põe no /proc o processo principal, 10, os filhos 11 e 12, e o 13, que
// ainda não é filho.
func (b *box) workers() {
	b.t.Helper()
	withDirs(b.t, b.disk, "/run", "/proc/10/task/10", "/proc/11", "/proc/12", "/proc/13")
	for name, text := range map[string]string{nginxPID: "10\n", children: "11 12 ",
		cmdline("11"): worker, cmdline("12"): "nginx: cache manager process", cmdline("13"): worker} {
		checkErr(b.t, b.disk.WriteFile(name, []byte(text), 0o444))
	}
}

// TestReloadEspera: os processos 11 e 12 são os antigos, e o reload põe o 13, que
// nunca sai. waited é quantas vezes a espera dormiu.
func TestReloadEspera(t *testing.T) {
	const full = int(swapLimit / swapPeriod)
	type step func(b *box, p *platform, cancel func())
	gone := func(pid string) step {
		return func(b *box, _ *platform, _ func()) { checkErr(b.t, b.disk.Remove(cmdline(pid))) }
	}
	says := func(pid, name string) step {
		return func(b *box, _ *platform, _ func()) {
			checkErr(b.t, b.disk.WriteFile(cmdline(pid), []byte(name), 0o444))
		}
	}
	blind := func(name string) step {
		return func(b *box, p *platform, _ func()) { p.files = unread{b.disk, name} }
	}
	cases := []struct {
		name   string
		before []step
		during map[int]step // depois de cada sono
		waited int
	}{
		{"somem", nil, map[int]step{2: gone("11"), 4: gone("12")}, 4},
		{"ficam_saindo", nil, map[int]step{1: says("12", leaving), 3: says("11", leaving)}, 3},
		{"nao_saem", nil, nil, full},
		{"um_nao_sai", nil, map[int]step{1: gone("11")}, full},
		{"pid_de_outro_programa", nil, map[int]step{1: gone("11"), 2: says("12", "vim\x00nginx: x")}, 2},
		{"zumbi", nil, map[int]step{1: gone("11"), 2: says("12", "")}, 2},
		{"cancelado", nil, map[int]step{2: func(_ *box, _ *platform, cancel func()) { cancel() }}, 2},
		{"primeiro_start", []step{func(b *box, _ *platform, _ func()) { checkErr(b.t, b.disk.Remove(nginxPID)) }}, nil, 0},
		{"pid_ilegivel", []step{blind(nginxPID)}, nil, 0},
		{"filhos_ilegiveis", []step{blind(children)}, nil, 0},
		{"nome_ilegivel", []step{gone("12"), blind(cmdline("11"))}, nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, b := newBox(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			b.workers()
			for _, do := range c.before {
				do(b, p, cancel)
			}
			b.tested = true
			b.after = func(int) { checkErr(t, b.disk.WriteFile(children, []byte("11 12 13 "), 0o444)) }
			waited := 0
			p.pause = func(d time.Duration) {
				b.clock.Advance(d)
				if waited++; c.during[waited] != nil {
					c.during[waited](b, p, cancel)
				}
			}
			checkErr(t, p.reload(ctx))
			if waited != c.waited || !slices.Equal(b.calls, []string{"systemctl reload nginx"}) {
				t.Errorf("dormiu %d vezes, quer %d; rodou %q", waited, c.waited, b.calls)
			}
		})
	}
}

// TestReloadFalhou: sem a troca, não há o que esperar.
func TestReloadFalhou(t *testing.T) {
	p, b := newBox(t)
	b.hook = func(int, host.Call) (bool, error) { return true, nil }
	p.pause = func(time.Duration) { t.Error("esperou") }
	b.workers()
	checkErr(t, p.reload(context.Background()), "recarregar o nginx", "falhou")
	b.hook = func(int, host.Call) (bool, error) { return true, host.ErrNoRoot }
	if err := p.reload(context.Background()); !errors.Is(err, host.ErrNoRoot) {
		t.Errorf("erro = %v", err)
	}
}
