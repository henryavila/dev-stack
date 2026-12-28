package linux

import (
	"context"
	"embed"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// Saídas reais dos comandos num Ubuntu 26.04. As que têm vários pacotes foram
// cortadas.
//
//go:embed testdata/*.txt
var outputs embed.FS

func output(t *testing.T, name string) string {
	t.Helper()
	data, err := outputs.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const testData = "/home/pessoa/.local/share/devstack"

// spy repassa as chamadas ao roteiro, guarda cada uma e deixa o teste olhar o
// host no meio do caminho.
type spy struct {
	*testkit.Exec
	calls []host.Call
	see   func(c host.Call)
}

func (s *spy) Run(ctx context.Context, c host.Call) (host.Result, error) {
	s.calls = append(s.calls, c)
	if s.see != nil {
		s.see(c)
	}
	return s.Exec.Run(ctx, c)
}

func newTest(t *testing.T, steps ...testkit.Step) (*platform, *spy, *testkit.FS) {
	t.Helper()
	s, files := &spy{Exec: testkit.NewExec(steps)}, testkit.NewFS()
	t.Cleanup(func() {
		if rest := s.Rest(); len(rest) != 0 {
			t.Errorf("comandos que não rodaram: %+v", rest)
		}
	})
	return newPlatform(host.Ports{FS: files, Exec: s, Data: testData}), s, files
}

// step é um comando sem root, e rooted, um de root; argv separado por espaço.
func step(argv string, code int, out string) testkit.Step {
	return testkit.Step{
		Call:   host.Call{Argv: strings.Split(argv, " ")},
		Result: host.Result{Code: code, Stdout: []byte(out)},
	}
}

func rooted(argv string, code int, out string) testkit.Step {
	s := step("env LC_ALL=C "+argv, code, out)
	s.Call.Root = true
	return s
}

func failing(s testkit.Step, err error, stderr string) testkit.Step {
	s.Err, s.Result.Stderr = err, []byte(stderr)
	return s
}

func dpkg(name string, code int, out string) testkit.Step {
	s := step("dpkg-query -W FORMAT -- "+name, code, out)
	s.Call.Argv[2] = `-f=${db:Status-Status} ${Version}\n`
	return s
}

func policy(name, out string) testkit.Step { return step("apt-cache policy -- "+name, 0, out) }

func show(unit, out string) testkit.Step {
	return step("systemctl show "+unit+" --property=LoadState,UnitFileState,ActiveState", 0, out)
}

func update() testkit.Step {
	return rooted("DEBIAN_FRONTEND=noninteractive apt-get update --error-on=any", 0, "")
}

func aptInstall(name string) testkit.Step {
	return rooted("DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "+
		"-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold -- "+name, 0, "")
}

func port443(out string) testkit.Step { return rooted("ss -Hltnp sport = :443", 0, out) }

// checkErr confere que o erro traz cada trecho; sem trecho, que não há erro.
func checkErr(t *testing.T, err error, parts ...string) {
	t.Helper()
	if len(parts) == 0 {
		if err != nil {
			t.Fatalf("erro = %v, quer nil", err)
		}
		return
	}
	if err == nil {
		t.Fatalf("erro = nil, quer um com %q", parts)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("erro = %q, sem %q", err, part)
		}
	}
}

func TestProbe(t *testing.T) {
	for goos, want := range map[string]bool{"linux": true, "darwin": false, "windows": false, "": false} {
		if got := Probe(testkit.NewFS().ReadOnly(), goos); got != want {
			t.Errorf("Probe(%q) = %v", goos, got)
		}
	}
}

// TestLeitura prova que a porta de leitura não vira a completa, que cada
// comando dela está declarado, com o limite, e que o nome do pacote é o único
// pedaço livre da declaração.
func TestLeitura(t *testing.T) {
	steps := []testkit.Step{
		show("redis-server.service", output(t, "unit-missing")), dpkg("redis-server", 1, ""),
		policy("redis-server", output(t, "policy-redis")),
		show("nginx.service", output(t, "unit-up")), dpkg("nginx", 0, output(t, "dpkg-installed")),
	}
	exec := testkit.NewExec(steps)
	ro := NewRead(host.ReadPorts{Exec: exec.Read(Observations())})
	if _, ok := ro.(host.Platform); ok {
		t.Error("a porta de leitura implementa host.Platform")
	}
	if ro.ID() != domain.PlatformLinux {
		t.Errorf("ID = %q", ro.ID())
	}
	for _, id := range []string{"redis", "nginx"} {
		if _, err := ro.Service(context.Background(), id); err != nil {
			t.Errorf("Service(%s): %v", id, err)
		}
	}
	if len(exec.Rest()) != 0 {
		t.Errorf("sobraram %+v", exec.Rest())
	}
	for _, argv := range []string{
		"dpkg-query -W nginx", "dpkg-query -l", "apt-cache show nginx", "apt-cache policy nginx",
		"systemctl show ssh.service --property=LoadState,UnitFileState,ActiveState",
		"systemctl stop nginx.service", "ss -Hltnp", "apt-get update --error-on=any",
	} {
		if _, ok := domain.Match(Observations(), strings.Split(argv, " ")); ok {
			t.Errorf("a declaração aceita %q", argv)
		}
	}
}

// TestIdioma prova que toda chamada fixa o idioma, nos dois jeitos, e o limite
// de cada uma.
func TestIdioma(t *testing.T) {
	p, s, _ := newTest(t, dpkg("nginx", 1, ""), port443(""), update(),
		policy("nginx", output(t, "policy-nginx")), aptInstall("nginx"),
		rooted("systemctl enable --now nginx.service", 0, ""))
	checkErr(t, p.InstallService(context.Background(), "nginx"))
	want := []time.Duration{10 * time.Second, 10 * time.Second, 10 * time.Minute, 30 * time.Second,
		10 * time.Minute, 3 * time.Minute}
	for i, c := range s.calls {
		if c.Limit != want[i] {
			t.Errorf("%q: limite %v, quer %v", c.Argv, c.Limit, want[i])
		}
		if c.Root && len(c.Env) != 0 { // o Exec real recusa
			t.Errorf("%q: Env em chamada de root", c.Argv)
		}
		if !c.Root && !slices.Equal(c.Env, []string{"LC_ALL=C"}) {
			t.Errorf("%q: Env = %q", c.Argv, c.Env)
		}
	}
}

// TestContratoRecusas compara o adaptador com o fake: as mesmas recusas, sem
// rodar nenhum comando que muda o host.
func TestContratoRecusas(t *testing.T) {
	ctx := context.Background()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	type call func(ctx context.Context, p host.Platform) error
	pkg := func(name string) call {
		return func(ctx context.Context, p host.Platform) error {
			_, err := p.Package(ctx, name)
			return errors.Join(err, p.InstallPackage(ctx, name))
		}
	}
	service := func(ctx context.Context, p host.Platform) error {
		_, err := p.Service(ctx, "mysql")
		for _, f := range []func(context.Context, string) error{p.InstallService, p.StartService, p.RemoveService} {
			if f(ctx, "mysql") == nil {
				return nil
			}
		}
		return err
	}
	absent := []testkit.Step{dpkg("redis-server", 1, "")}
	cases := []struct {
		name  string
		ctx   context.Context
		steps []testkit.Step
		call  call
	}{
		{"nome_vazio", ctx, nil, pkg("")}, {"nome_remove", ctx, nil, pkg("nginx-")},
		{"nome_ponto", ctx, nil, pkg("nginx.")}, {"nome_opcao", ctx, nil, pkg("--purge")},
		{"nome_versao", ctx, nil, pkg("nginx=1")}, {"nome_glob", ctx, nil, pkg("nginx*")},
		{"nome_linha", ctx, nil, pkg("nginx\nredis")}, {"nome_maiusculo", ctx, nil, pkg("Nginx")},
		{"nome_de_uma_letra", ctx, nil, pkg("r")}, {"nome_arquitetura", ctx, nil, pkg("nginx:i386")},
		{"cancelado", cancelled, nil, pkg("nginx")},
		{"servico_desconhecido", ctx, nil, service},
		{"sobe_sem_instalar", ctx, absent, func(ctx context.Context, p host.Platform) error { return p.StartService(ctx, "redis") }},
		{"para_sem_instalar", ctx, absent, func(ctx context.Context, p host.Platform) error { return p.RemoveService(ctx, "redis") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			real, s, _ := newTest(t, c.steps...)
			for name, p := range map[string]host.Platform{"fake": testkit.NewPlatform(domain.PlatformLinux), "real": real} {
				err := c.call(c.ctx, p)
				if err == nil {
					t.Errorf("%s: aceito", name)
				}
				if errors.Is(err, context.Canceled) != (c.ctx.Err() != nil) {
					t.Errorf("%s: erro = %v", name, err)
				}
			}
			// A chamada fora do roteiro também é erro: não pode ser ela a recusa.
			if len(s.calls) != len(c.steps) {
				t.Errorf("rodou %+v, quer só %d comandos", s.calls, len(c.steps))
			}
		})
	}
}

// TestAreasPendentes: nenhuma área do M1-22 responde como se tivesse feito.
func TestAreasPendentes(t *testing.T) {
	ctx := context.Background()
	p, _, _ := newTest(t)
	_, site := p.Site(ctx, "a.test")
	_, trusted := p.CATrusted(ctx, nil)
	_, hosts := p.Hosts(ctx)
	_, open := p.CanTraverse(ctx, "/x")
	for i, err := range []error{
		site, trusted, hosts, open, p.WriteSite(ctx, "a.test", host.SiteFiles{}), p.RemoveSite(ctx, "a.test"),
		p.TrustCA(ctx, nil), p.UntrustCA(ctx, nil), p.EditHosts(ctx, nil, nil), p.AllowTraverse(ctx, "/x"),
	} {
		if err == nil {
			t.Errorf("método %d não devolve erro", i)
		}
	}
	if cert, key := p.SitePaths("a.test"); cert != "" || key != "" {
		t.Errorf("SitePaths = %q, %q", cert, key)
	}
}
