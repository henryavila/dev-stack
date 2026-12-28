package linux

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func TestCleanVersion(t *testing.T) {
	for in, want := range map[string]string{
		"5:8.0.5-1ubuntu0.1": "8.0.5", "1.28.3-2ubuntu1.16": "1.28.3", "7.18.2+dfsg+~cs3.2.0-1build1": "7.18.2",
		"1:2.0": "2.0", "3.6.8": "3.6.8", "": "",
	} {
		if got := cleanVersion(in); got != want {
			t.Errorf("cleanVersion(%q) = %q, quer %q", in, got, want)
		}
	}
}

func TestPackage(t *testing.T) {
	cases := []struct {
		name string
		code int
		out  string
		want host.PackageState
		err  []string
	}{
		{"instalado", 0, output(t, "dpkg-installed"), host.PackageState{Installed: true, Version: "5.3"}, nil},
		{"removido_com_config", 0, output(t, "dpkg-config-files"), host.PackageState{}, nil},
		{"ausente", 1, "", host.PackageState{}, nil},
		{"citado_por_outro", 0, "not-installed \n", host.PackageState{}, nil},
		{"pela_metade", 0, "half-configured 1.2-1\n", host.PackageState{}, nil},
		{"pela_metade_nos_arquivos", 0, "half-installed 1.2-1\n", host.PackageState{}, nil},
		{"espera_o_gatilho_de_outro", 0, "triggers-awaited 1.2-1\n", host.PackageState{Installed: true, Version: "1.2"}, nil},
		{"espera_gatilho", 0, "triggers-pending 1.2-1\n", host.PackageState{Installed: true, Version: "1.2"}, nil},
		{"duas_arquiteturas", 0, "not-installed \ninstalled 2.39-1\n", host.PackageState{Installed: true, Version: "2.39"}, nil},
		{"outro_codigo", 2, "", host.PackageState{}, []string{"código 2"}},
		{"saida_vazia", 0, "", host.PackageState{}, []string{"saída inesperada"}},
		{"estado_desconhecido", 0, "bom 1.0\n", host.PackageState{}, []string{"saída inesperada"}},
		{"sem_versao", 0, "installed \n", host.PackageState{}, []string{"saída inesperada"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _, _ := newTest(t, dpkg("bash", c.code, c.out))
			got, err := p.Package(context.Background(), "bash")
			checkErr(t, err, c.err...)
			if got != c.want {
				t.Errorf("= %+v, quer %+v", got, c.want)
			}
		})
	}
}

func TestParsePolicy(t *testing.T) {
	cases := []struct{ file, name, want string }{
		{"policy-redis", "redis-server", "5:8.0.5-1ubuntu0.1"},
		{"policy-installed", "libc6", "2.43-2ubuntu2.9"},
		{"policy-virtual", "mail-transport-agent", ""},
		{"policy-nginx-plus", "nginx+", ""},
		{"policy-libc6-regexp", "libc6.dev", ""},
		// O nome exato no meio dos que a expressão casou.
		{"policy-nginx-plus", "libnginx-mod-stream-geoip2", "1:3.4-7build3"},
	}
	for _, c := range cases {
		if got, err := parsePolicy(output(t, c.file), c.name); err != nil || got != c.want {
			t.Errorf("%s: %q = %q, %v; quer %q", c.file, c.name, got, err, c.want)
		}
	}
	for _, out := range []string{"a:\n", "a:\n  Installed: (none)\nb:\n  Candidate: 1\n"} {
		if got, err := parsePolicy(out, "a"); err == nil {
			t.Errorf("parsePolicy(%q) = %q, quer erro", out, got)
		}
	}
}

func TestInstallPackage(t *testing.T) {
	cases := []struct {
		name  string
		pkg   string
		steps []testkit.Step
		err   []string
	}{
		{"novo", "redis-server", []testkit.Step{dpkg("redis-server", 1, ""), update(),
			policy("redis-server", output(t, "policy-redis")), aptInstall("redis-server")}, nil},
		{"ja_instalado", "bash", []testkit.Step{dpkg("bash", 0, output(t, "dpkg-installed"))}, nil},
		{"nome_lido_como_nginx", "nginx+", []testkit.Step{dpkg("nginx+", 1, ""), update(),
			policy("nginx+", output(t, "policy-nginx-plus"))}, []string{`"nginx+"`, "nome exato"}},
		{"nome_lido_como_expressao", "libc6.dev", []testkit.Step{dpkg("libc6.dev", 1, ""), update(),
			policy("libc6.dev", output(t, "policy-libc6-regexp"))}, []string{`"libc6.dev"`, "nome exato"}},
		{"virtual", "mail-transport-agent", []testkit.Step{dpkg("mail-transport-agent", 1, ""), update(),
			policy("mail-transport-agent", output(t, "policy-virtual"))}, []string{"nome exato"}},
		{"nginx_com_a_porta_de_outro", "nginx", []testkit.Step{dpkg("nginx", 1, ""),
			port443(`LISTEN 0 4096 *:443 *:* users:(("caddy",pid=7,fd=3))` + "\n")}, []string{`"caddy"`}},
		{"policy_falha", "redis-server", []testkit.Step{dpkg("redis-server", 1, ""), update(),
			step("apt-cache policy -- redis-server", 100, "")}, []string{"código 100"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _, _ := newTest(t, c.steps...)
			checkErr(t, p.InstallPackage(context.Background(), c.pkg), c.err...)
		})
	}
}

// TestUpdateUmaVez: dois pacotes, um update; o que falhou é tentado de novo.
func TestUpdateUmaVez(t *testing.T) {
	broken := update()
	broken.Result.Code = 100
	p, _, _ := newTest(t,
		dpkg("redis-server", 1, ""), broken,
		dpkg("redis-server", 1, ""), update(), policy("redis-server", output(t, "policy-redis")), aptInstall("redis-server"),
		dpkg("libc6", 1, ""), policy("libc6", output(t, "policy-installed")), aptInstall("libc6"))
	checkErr(t, p.InstallPackage(context.Background(), "redis-server"), "atualizar as listas")
	checkErr(t, p.InstallPackage(context.Background(), "redis-server"))
	checkErr(t, p.InstallPackage(context.Background(), "libc6"))
}

// TestAptFalha prova que o erro do apt diz o que fazer.
func TestAptFalha(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		stderr string
		want   []string
	}{
		{"ocupado", nil, "E: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 41 (apt-get)\n" +
			"E: Unable to acquire the dpkg frontend lock (/var/lib/dpkg/lock-frontend), is another process using it?\n",
			[]string{"process 41 (apt-get)", "espere ele terminar"}},
		{"ocupado_so_a_trava", nil, "E: Could not get lock /var/cache/apt/archives/lock.\n", []string{"espere ele terminar"}},
		{"ocupado_so_a_pasta", nil, "E: Unable to lock directory /var/lib/apt/lists/\n", []string{"espere ele terminar"}},
		{"ocupado_so_o_dpkg", nil, "E: Unable to acquire the dpkg frontend lock (x), are you root?\n", []string{"espere ele terminar"}},
		{"dependencia", nil, "E: Unmet dependencies. Try 'apt --fix-broken install' with no packages.\n",
			[]string{"rode sudo apt --fix-broken install"}},
		{"sem_sudo", host.ErrNoRoot, "", []string{"sudo -v"}},
		{"limite", host.ErrLimit, "", []string{"limite", "sudo dpkg --configure -a"}},
		{"outro", nil, "E: disco cheio\n", []string{"instalar o pacote redis-server", "código 100", "disco cheio"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			last := failing(aptInstall("redis-server"), c.err, c.stderr)
			last.Result.Code = 100
			p, _, _ := newTest(t, dpkg("redis-server", 1, ""), update(), policy("redis-server", output(t, "policy-redis")), last)
			err := p.InstallPackage(context.Background(), "redis-server")
			checkErr(t, err, c.want...)
			if c.err != nil && !errors.Is(err, c.err) {
				t.Errorf("erro = %v, quer que seja %v", err, c.err)
			}
		})
	}
}

// refusal é o que o apt diz, com código 100, enquanto o dpkg não for consertado.
const refusal = "E: dpkg was interrupted, you must manually run 'sudo dpkg --configure -a' to correct the problem. \n"

// afterExec chama after depois de cada comando.
type afterExec struct {
	host.Exec
	after func()
}

func (e afterExec) Run(ctx context.Context, c host.Call) (host.Result, error) {
	defer e.after()
	return e.Exec.Run(ctx, c)
}

// fix é o conserto do dpkg.
func fix(code int, err error, stderr string) testkit.Step {
	return failing(rooted("DEBIAN_FRONTEND=noninteractive dpkg --force-confdef --force-confold --configure -a", code, ""), err, stderr)
}

// TestAptConsertaDpkg: só a recusa exata dispara o conserto, uma vez, e o mesmo
// apt-get se repete, uma vez, também se o conserto sai em erro. Comando a mais ou a menos que o roteiro é falha.
func TestAptConsertaDpkg(t *testing.T) {
	const pkg = "redis-server"
	install := func(code int, err error, stderr string) testkit.Step {
		s := failing(aptInstall(pkg), err, stderr)
		s.Result.Code = code
		return s
	}
	refused, done := install(100, nil, refusal), install(0, nil, "")
	broken := fix(1, nil, "dpkg: error processing package outro\n")
	cases := []struct {
		name  string
		steps []testkit.Step
		stop  int // cancela logo depois do passo de número stop
		want  []string
	}{
		{"conserta", []testkit.Step{refused, fix(0, nil, ""), done}, 0, nil},
		{"com_aviso_antes", []testkit.Step{install(100, nil, "W: aviso\n"+refusal), fix(0, nil, ""), done}, 0, nil},
		{"conserto_em_erro_e_repeticao_passa", []testkit.Step{refused, broken, done}, 0, nil},
		{"conserto_em_erro_e_repeticao_falha", []testkit.Step{refused, broken, install(100, nil, "E: disco cheio\n")}, 0,
			[]string{"consertar o dpkg: código 1", "package outro", "instalar o pacote redis-server: código 100", "disco cheio", "rode sudo dpkg --configure -a e repita"}},
		{"conserto_em_erro_e_repeticao_sem_sudo", []testkit.Step{refused, broken, install(0, host.ErrNoRoot, "")}, 0, []string{"package outro", "sudo -v"}},
		{"conserto_nao_rodou", []testkit.Step{refused, fix(126, nil, "")}, 0, []string{"consertar o dpkg", "rode sudo dpkg --configure -a e repita"}},
		{"cancelado_no_conserto_em_erro", []testkit.Step{refused, broken}, 2, []string{"package outro", context.Canceled.Error()}},
		{"conserto_no_limite", []testkit.Step{refused, fix(0, host.ErrLimit, "")}, 0, []string{"consertar o dpkg", "rode sudo dpkg --configure -a e repita"}},
		{"recusa_de_novo", []testkit.Step{refused, fix(0, nil, ""), refused}, 0,
			[]string{"o dpkg foi consertado", "instalar o pacote redis-server", "código 100", "rode sudo dpkg --configure -a e repita"}},
		{"repeticao_sem_sudo", []testkit.Step{refused, fix(0, nil, ""), install(0, host.ErrNoRoot, "")}, 0, []string{"o dpkg foi consertado", "sudo -v"}},
		{"trava_ocupada", []testkit.Step{install(100, nil, "E: Could not get lock /var/lib/dpkg/lock-frontend.\n")}, 0, []string{"espere ele terminar"}},
		{"dito_por_um_pacote", []testkit.Step{install(100, nil, "postinst: E: dpkg was interrupted, you must manually run 'sudo dpkg --configure -a'\n")}, 0, []string{"código 100"}},
		// Produzido com o apt 3.2.2: a frase vem do config de um pacote.
		{"dito_por_um_pacote_com_E", []testkit.Step{install(100, nil, refusal+"E: Sub-process /usr/bin/dpkg returned an error code (1)\n")}, 0, []string{"código 100"}},
		{"com_linha_vazia_no_fim", []testkit.Step{install(100, nil, refusal+"\n \n"), fix(0, nil, ""), done}, 0, nil},
		{"outro_codigo", []testkit.Step{install(1, nil, refusal)}, 0, []string{"código 1"}},
		{"nao_rodou", []testkit.Step{install(100, host.ErrNoRoot, refusal)}, 0, []string{"sudo -v"}},
		{"cancelado_na_recusa", []testkit.Step{refused}, 1, []string{"consertar o dpkg", context.Canceled.Error()}},
		{"cancelado_no_conserto", []testkit.Step{refused, fix(0, nil, "")}, 2, []string{"o dpkg foi consertado", context.Canceled.Error()}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := []testkit.Step{dpkg(pkg, 1, ""), update(), policy(pkg, output(t, "policy-redis"))}
			p, s, _ := newTest(t, append(before, c.steps...)...)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			p.exec = afterExec{s, func() {
				if c.stop != 0 && len(s.calls) == len(before)+c.stop {
					cancel()
				}
			}}
			err := p.InstallPackage(ctx, pkg)
			checkErr(t, err, c.want...)
			if got, want := len(s.calls), len(before)+len(c.steps); c.stop == 0 && got != want {
				t.Errorf("%d comandos, quer %d", got, want)
			}
			// Depois do conserto, o host mudou: ErrNoRoot diria que não (ADR 0010).
			if changed := len(c.steps) == 3; changed && errors.Is(err, host.ErrNoRoot) {
				t.Errorf("erro = %v, e o dpkg já foi consertado", err)
			}
		})
	}
}

// TestUpdateLimite: o update não mexe no dpkg; a dica é a rede.
func TestUpdateLimite(t *testing.T) {
	p, _, _ := newTest(t, dpkg("redis-server", 1, ""), failing(update(), host.ErrLimit, ""))
	err := p.InstallPackage(context.Background(), "redis-server")
	checkErr(t, err, "atualizar as listas", "rede", "repositório")
	if !errors.Is(err, host.ErrLimit) || strings.Contains(err.Error(), "dpkg") {
		t.Errorf("erro = %v", err)
	}
}

// aptWatch responde a duas instalações ao mesmo tempo e conta os apt-get.
type aptWatch struct {
	active, overlap, updates, installs atomic.Int64
}

func (w *aptWatch) Run(_ context.Context, c host.Call) (host.Result, error) {
	switch {
	case c.Argv[0] == "dpkg-query":
		return host.Result{Code: 1}, nil
	case c.Argv[0] == "apt-cache":
		return host.Result{Stdout: []byte(c.Argv[3] + ":\n  Candidate: 1.0\n")}, nil
	case slices.Contains(c.Argv, "update"):
		w.updates.Add(1)
	default:
		w.installs.Add(1)
	}
	if w.active.Add(1) > 1 {
		w.overlap.Add(1)
	}
	time.Sleep(5 * time.Millisecond)
	w.active.Add(-1)
	return host.Result{}, nil
}

func TestInstalaAoMesmoTempo(t *testing.T) {
	w := &aptWatch{}
	p := newPlatform(host.Ports{FS: testkit.NewFS(), Exec: w, Data: testData})
	var wg sync.WaitGroup
	for _, name := range []string{"acl", "curl", "redis-server"} {
		wg.Go(func() {
			if err := p.InstallPackage(context.Background(), name); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Go(func() {
		if err := p.RefreshPackages(context.Background()); err != nil {
			t.Error(err)
		}
	})
	wg.Wait()
	if w.overlap.Load() != 0 || w.updates.Load() != 1 || w.installs.Load() != 3 {
		t.Errorf("%d apt sobrepostos, %d update, %d install", w.overlap.Load(), w.updates.Load(), w.installs.Load())
	}
}

// TestRefreshPackages: a vez é a mesma do InstallPackage, nas duas ordens, e a
// que falhou não conta.
func TestRefreshPackages(t *testing.T) {
	ctx := context.Background()
	install := []testkit.Step{policy("redis-server", output(t, "policy-redis")), aptInstall("redis-server")}
	t.Run("antes_de_instalar", func(t *testing.T) {
		p, _, _ := newTest(t, append([]testkit.Step{failing(update(), host.ErrNoRoot, ""), update(), dpkg("redis-server", 1, "")}, install...)...)
		if err := p.RefreshPackages(ctx); !errors.Is(err, host.ErrNoRoot) {
			t.Errorf("erro = %v", err)
		}
		checkErr(t, errors.Join(p.RefreshPackages(ctx), p.RefreshPackages(ctx), p.InstallPackage(ctx, "redis-server")))
	})
	t.Run("depois_de_instalar", func(t *testing.T) {
		p, _, _ := newTest(t, append([]testkit.Step{dpkg("redis-server", 1, ""), update()}, install...)...)
		checkErr(t, errors.Join(p.InstallPackage(ctx, "redis-server"), p.RefreshPackages(ctx)))
	})
}
