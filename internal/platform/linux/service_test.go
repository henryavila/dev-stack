package linux

import (
	"context"
	"errors"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	enableNginx = "systemctl enable --now nginx.service"
	enableRedis = "systemctl enable --now redis-server.service"
	stopRedis   = "systemctl disable --now redis-server.service"
	caddy       = `LISTEN 0 4096 *:443 *:* users:(("caddy",pid=7,fd=3))` + "\n"
)

func redisInstalled() testkit.Step { return dpkg("redis-server", 0, "installed 5:8.0.5-1ubuntu0.1\n") }

func TestService(t *testing.T) {
	const unit = "redis-server.service"
	up := host.ServiceState{Installed: true, Enabled: true, Active: true, Version: "8.0.5"}
	stopped := host.ServiceState{Installed: true, Version: "8.0.5"}
	cases := []struct {
		name  string
		steps []testkit.Step
		want  host.ServiceState
		err   []string
	}{
		{"de_pe", []testkit.Step{show(unit, output(t, "unit-up")), redisInstalled()}, up, nil},
		{"recarregando", []testkit.Step{show(unit, "LoadState=loaded\nActiveState=reloading\nUnitFileState=enabled\n"),
			redisInstalled()}, up, nil},
		{"recarregando_no_systemd_novo", []testkit.Step{show(unit, "LoadState=loaded\nActiveState=refreshing\nUnitFileState=enabled\n"),
			redisInstalled()}, up, nil},
		{"parado", []testkit.Step{show(unit, "LoadState=loaded\nActiveState=inactive\nUnitFileState=disabled\n"),
			redisInstalled()}, stopped, nil},
		{"caido_e_so_ate_o_boot", []testkit.Step{show(unit, "LoadState=loaded\nActiveState=failed\nUnitFileState=enabled-runtime\n"),
			redisInstalled()}, stopped, nil},
		{"ausente", []testkit.Step{show(unit, output(t, "unit-missing")), dpkg("redis-server", 1, ""),
			policy("redis-server", output(t, "policy-redis"))}, host.ServiceState{Candidate: "8.0.5"}, nil},
		{"unit_de_fora_do_pacote", []testkit.Step{show(unit, output(t, "unit-up")), dpkg("redis-server", 1, ""),
			policy("redis-server", "")}, host.ServiceState{}, nil},
		{"sem_systemd", []testkit.Step{step("systemctl show "+unit+" --property=LoadState,UnitFileState,ActiveState", 1, "")},
			host.ServiceState{}, []string{unit, "código 1"}},
		{"saida_incompleta", []testkit.Step{show(unit, "LoadState=loaded\n")}, host.ServiceState{}, []string{"UnitFileState"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _, _ := newTest(t, c.steps...)
			got, err := p.Service(context.Background(), "redis")
			checkErr(t, err, c.err...)
			if got != c.want {
				t.Errorf("= %+v, quer %+v", got, c.want)
			}
		})
	}
}

func TestServicoAplica(t *testing.T) {
	nginxNew := []testkit.Step{dpkg("nginx", 1, ""), port443("")}
	nginxOld := dpkg("nginx", 0, "installed 1.28.3-2ubuntu1.16\n")
	apt := []testkit.Step{update(), policy("nginx", output(t, "policy-nginx")), aptInstall("nginx")}
	install, start, remove := host.Platform.InstallService, host.Platform.StartService, host.Platform.RemoveService
	cases := []struct {
		name  string
		id    string
		do    func(host.Platform, context.Context, string) error
		steps []testkit.Step
		err   []string
	}{
		{"instala_redis_sem_olhar_porta", "redis", install, []testkit.Step{dpkg("redis-server", 1, ""), update(),
			policy("redis-server", output(t, "policy-redis")), aptInstall("redis-server"), rooted(enableRedis, 0, "")}, nil},
		{"instala_nginx", "nginx", install, append(append(nginxNew, apt...), rooted(enableNginx, 0, "")), nil},
		{"instala_o_que_ja_esta", "nginx", install, []testkit.Step{nginxOld, port443(output(t, "ss-nginx")),
			rooted(enableNginx, 0, "")}, nil},
		{"instala_com_a_porta_de_outro", "nginx", install, []testkit.Step{dpkg("nginx", 1, ""), port443(caddy)},
			[]string{"443", `"caddy"`}},
		{"sobe_com_a_porta_de_outro", "nginx", start, []testkit.Step{nginxOld, port443(caddy)}, []string{"443", `"caddy"`}},
		{"sobe_sem_ver_a_porta", "nginx", start, []testkit.Step{nginxOld, rooted("ss -Hltnp sport = :443", 1, "")},
			[]string{"conferir a porta 443"}},
		{"sobe", "redis", start, []testkit.Step{redisInstalled(), rooted(enableRedis, 0, "")}, nil},
		{"nao_sobe", "redis", start, []testkit.Step{redisInstalled(),
			failing(rooted(enableRedis, 1, ""), nil, "Job for redis-server.service failed.\n")},
			[]string{"subir o serviço redis", "Job for redis-server.service failed."}},
		{"para", "redis", remove, []testkit.Step{redisInstalled(), rooted(stopRedis, 0, "")}, nil},
		{"nao_para", "redis", remove, []testkit.Step{redisInstalled(), rooted(stopRedis, 5, "")}, []string{"código 5"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _, _ := newTest(t, c.steps...)
			checkErr(t, c.do(p, context.Background(), c.id), c.err...)
		})
	}
}

// TestSudoVenceNoMeio: ErrNoRoot diz ao state que nada mudou. Depois de o
// pacote entrar, não pode ser ele.
func TestSudoVenceNoMeio(t *testing.T) {
	p, _, _ := newTest(t, dpkg("redis-server", 1, ""), update(), policy("redis-server", output(t, "policy-redis")),
		aptInstall("redis-server"), failing(rooted(enableRedis, 0, ""), host.ErrNoRoot, ""))
	err := p.InstallService(context.Background(), "redis")
	checkErr(t, err, "foi instalado", "sudo -v")
	if errors.Is(err, host.ErrNoRoot) {
		t.Errorf("erro = %v: é ErrNoRoot com o pacote já instalado", err)
	}
}

func TestCheckOwners(t *testing.T) {
	s, err := lookupService("nginx")
	checkErr(t, err)
	mine := output(t, "ss-nginx")
	cases := []struct {
		name, out string
		err       []string
	}{
		{"livre", "", nil}, {"nginx", mine, nil}, {"outro", caddy, []string{`"caddy"`}},
		{"nginx_e_outro", mine + caddy, []string{`"caddy"`}},
		{"divide_com_outro", `LISTEN 0 1 *:443 *:* users:(("nginx",pid=1,fd=2),("caddy",pid=7,fd=3))`, []string{`"caddy"`}},
		{"parecido", `LISTEN 0 1 *:443 *:* users:(("nginx-x",pid=1,fd=2))`, []string{`"nginx-x"`}},
		{"de_fora", "LISTEN 0 511 0.0.0.0:443 0.0.0.0:*\n", []string{"fora deste sistema"}},
		{"controle", "LISTEN 0 1 *:443 *:* users:((\"a\x1b[31mb\",pid=1,fd=2))", []string{`"ab"`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { checkErr(t, checkOwners(c.out, s), c.err...) })
	}
}
