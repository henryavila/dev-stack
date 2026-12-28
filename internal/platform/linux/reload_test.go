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
		cmdline("11"): worker, cmdline("12"): worker, cmdline("13"): worker} {
		checkErr(b.t, b.disk.WriteFile(name, []byte(text), 0o444))
	}
}

// swapStep muda a máquina num ponto da espera.
type swapStep func(b *box, p *platform, cancel func())

func gone(pid string) swapStep {
	return func(b *box, _ *platform, _ func()) { checkErr(b.t, b.disk.Remove(cmdline(pid))) }
}

func says(pid, name string) swapStep {
	return func(b *box, _ *platform, _ func()) {
		checkErr(b.t, b.disk.WriteFile(cmdline(pid), []byte(name), 0o444))
	}
}

func blind(name string) swapStep {
	return func(b *box, p *platform, _ func()) { p.files = unread{b.disk, name} }
}

// TestReloadEspera: os processos 11 e 12 são os antigos, e o reload põe o 13, que
// nunca sai. waited é quantas vezes a espera dormiu.
func TestReloadEspera(t *testing.T) {
	const full = 750 // 15 s, de 20 em 20 ms
	cases := []struct {
		name   string
		before []swapStep
		during map[int]swapStep // depois de cada sono
		waited int
		fail   bool
	}{
		{"somem", nil, map[int]swapStep{2: gone("11"), 4: gone("12")}, 4, false},
		{"ficam_saindo", nil, map[int]swapStep{1: says("12", leaving), 3: says("11", leaving)}, 3, false},
		{"nao_saem", nil, nil, full, true},
		{"um_nao_sai", nil, map[int]swapStep{1: gone("11")}, full, true},
		{"sai_no_fim", nil, map[int]swapStep{1: gone("11"), full: says("12", leaving)}, full, false},
		{"cancelado_no_fim", nil, map[int]swapStep{full: func(_ *box, _ *platform, cancel func()) { cancel() }}, full, false},
		{"some_da_leitura_no_fim", nil, map[int]swapStep{1: gone("11"), full: blind(cmdline("12"))}, full, false},
		{"o_que_nao_atende", []swapStep{says("12", "nginx: cache manager process")}, map[int]swapStep{1: gone("11")}, 1, false},
		{"pid_de_outro_programa", nil, map[int]swapStep{1: gone("11"), 2: says("12", "vim\x00nginx: worker process")}, 2, false},
		{"zumbi", nil, map[int]swapStep{1: gone("11"), 2: says("12", "")}, 2, false},
		{"cancelado", nil, map[int]swapStep{2: func(_ *box, _ *platform, cancel func()) { cancel() }}, 2, false},
		{"primeiro_start", []swapStep{func(b *box, _ *platform, _ func()) { checkErr(b.t, b.disk.Remove(nginxPID)) }}, nil, 0, false},
		{"pid_ilegivel", []swapStep{blind(nginxPID)}, nil, 0, false},
		{"filhos_ilegiveis", []swapStep{blind(children)}, nil, 0, false},
		{"nome_ilegivel", []swapStep{gone("12"), blind(cmdline("11"))}, nil, 0, false},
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
			var want []string
			if c.fail {
				want = []string{"não passou para a configuração nova", "/var/log/nginx/error.log", "rode sudo systemctl restart nginx e repita"}
			}
			checkErr(t, p.reload(ctx), want...)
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

// TestSiteReloadRecusado: o site que o nginx não carregou não conta como pronto, e
// o install repetido depois do restart o termina.
func TestSiteReloadRecusado(t *testing.T) {
	ctx, f := context.Background(), tlsSite(t, "um")
	b := startSite(t, nil)
	b.workers()
	p := b.platform()
	p.pause = b.clock.Advance
	checkErr(t, p.WriteSite(ctx, site, f), "falta recarregar", "não passou para a configuração nova")
	st, err := p.Site(ctx, site)
	checkErr(t, err)
	if !st.Exists || st.Conf != nil {
		t.Errorf("o site recusado aparece como pronto: %+v", st)
	}
	checkErr(t, b.disk.WriteFile(children, nil, 0o444))
	checkErr(t, p.WriteSite(ctx, site, f))
	checkSite(t, b, f)
}
