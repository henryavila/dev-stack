package linux

import (
	"context"
	"errors"
	"testing"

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
		{"interrompido", nil, "E: dpkg was interrupted, you must manually run 'sudo dpkg --configure -a' to correct the problem. \n",
			[]string{"rode sudo dpkg --configure -a e repita"}},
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
