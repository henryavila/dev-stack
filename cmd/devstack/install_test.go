package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// helperArg faz o binário de teste rodar como o devstack, com providers que
// chamam um script pelas portas reais: os do devstack pedem uma plataforma.
const helperArg = "devstack-com-provider"

// scripted é um provider cujo recurso é o arquivo <dir>/<id>, criado pelo
// <dir>/apply. O recurso existe como o pedido quando o arquivo existe.
type scripted struct {
	ro  host.ReadPorts
	rw  host.Ports
	dir string
}

func (p scripted) Observe(_ context.Context, r domain.Resource) (domain.State, error) {
	if _, err := p.ro.FS.Stat(filepath.Join(p.dir, r.ID)); err != nil {
		return domain.State{}, nil
	}
	return domain.State{Exists: true, Spec: r.Spec}, nil
}

type scriptedApplier struct{ scripted }

func (p scriptedApplier) Apply(ctx context.Context, a domain.Action) error {
	_, err := p.rw.Exec.Run(ctx, host.Call{
		Argv: []string{filepath.Join(p.dir, "apply"), filepath.Join(p.dir, a.Resource.ID)}, Limit: time.Minute,
	})
	return err
}

func scriptedProviders(dir string) []factory {
	var out []factory
	for _, k := range domain.ResourceKinds() {
		out = append(out, factory{
			describe:    func() provider.Descriptor { return provider.Descriptor{Kind: k, Removal: domain.RemovalNever} },
			newObserver: func(ro host.ReadPorts) provider.Observer { return scripted{ro: ro, dir: dir} },
			newApplier:  func(rw host.Ports) provider.Applier { return scriptedApplier{scripted{rw: rw, dir: dir}} },
		})
	}
	return out
}

// machine cria a pasta dos recursos com o script de aplicar.
func (s sandbox) machine(t *testing.T, script string) string {
	t.Helper()
	dir := filepath.Join(s.root, "maquina")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "apply"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// helper prepara o devstack com os providers de mentira da pasta dir.
func (s sandbox) helper(dir string, args ...string) (*exec.Cmd, *bytes.Buffer, *bytes.Buffer) {
	var out, errb bytes.Buffer
	cmd := exec.Command(os.Args[0], append([]string{helperArg, dir}, args...)...)
	cmd.Env, cmd.Dir, cmd.Stdout, cmd.Stderr = s.env, s.root, &out, &errb
	return cmd, &out, &errb
}

func (s sandbox) register(t *testing.T, name, toml string) {
	t.Helper()
	dir := s.project(t, name, toml)
	if code, out, errb := s.run(t, "", "project", "add", dir); code != 0 {
		t.Fatalf("add: %d %s %s", code, out, errb)
	}
}

// Sem adaptador de plataforma, nada é aplicado e nada sai ok.
func TestBinarioInstall(t *testing.T) {
	s := newSandbox(t)
	code, out, _ := s.run(t, "", "install", "--json")
	if env := envelope(t, out); code != 0 || env.Command != "install" || env.Items[0].State != domain.ItemSkip {
		t.Errorf("sem projeto: %d %s", code, out)
	}
	s.register(t, "p", needsTOML)
	code, out, errb := s.run(t, "", "install", "--json")
	env := envelope(t, out)
	if code != 2 || errb != "" || len(env.Items) != 1 || env.Items[0].ID != "package/acl" ||
		env.Items[0].State != domain.ItemUnverified || !strings.Contains(env.Items[0].Detail, "plataforma não suportada") {
		t.Errorf("sem plataforma: %d %s %s", code, out, errb)
	}
	if entries, err := os.ReadDir(s.home); err != nil || len(entries) != 0 {
		t.Errorf("HOME = %v, %v; quer vazio", entries, err)
	}
}

// O plano sai com uma linha por ação; a pasta com quebra de linha, que entra no
// valor do site, não forja outra.
func TestInstallTexto(t *testing.T) {
	s := newSandbox(t)
	s.register(t, "a\nok falso", "schema = 1\napt = [\"acl\", \"zip\"]\n[project]\nid = \"fixture-a\"\n"+
		"[sites.a]\ndomain = \"a.test\"\nroot = \"p\"\ntemplate = \"static\"\nhttps = \"off\"\n")
	cmd, out, errb := s.helper(s.machine(t, `: > "$1"`), "install")
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s%s", err, out, errb)
	}
	want := `ok plano
    create package/acl: não existe
    create package/zip: não existe
    create ca/local: não existe
    create service/nginx: pedido: run="started"; não existe
    create site/a.test: pedido: ` + `aliases="" domain="a.test" https="off" root="` + s.root + `/a\nok falso/p" template="static"; não existe
ok package/acl
    aplicado: create
`
	if !strings.HasPrefix(out.String(), want) || strings.Contains(out.String(), "\nok falso") {
		t.Errorf("texto = %s\nquer começar por %s", out, want)
	}
}

// Só o detalhe do plano quebra linha; o resto, e o controle dentro dela, não.
func TestVisible(t *testing.T) {
	const raw = "a\n\x1b[2Jb"
	for id, detail := range map[string]string{"plan": "a\n    \\x1b[2Jb", "outro": `a\n\x1b[2Jb`} {
		want := domain.Item{ID: id, Label: `a\n\x1b[2Jb`, Detail: detail, Hint: `a\n\x1b[2Jb`}
		visible(func(e domain.Event) {
			if !reflect.DeepEqual(e.Item, want) {
				t.Errorf("item = %+v, quer %+v", e.Item, want)
			}
		})(domain.Event{Item: domain.Item{ID: id, Label: raw, Detail: raw, Hint: raw}})
	}
}

// Ctrl-C com um comando que ignora o SIGTERM: o segundo sinal não encerra o
// devstack, a trava só sai quando o comando acabou, e o estado fica verdadeiro.
func TestInstallSinal(t *testing.T) {
	s := newSandbox(t)
	s.register(t, "p", needsTOML)
	pidFile := filepath.Join(s.root, "apply.pid")
	s.link(t, "mv", "sleep")
	dir := s.machine(t, "trap '' TERM\n: > \"$1\"\necho $$ > "+pidFile+".tmp\nmv "+pidFile+".tmp "+pidFile+"\nexec sleep 60\n")
	cmd, out, errb := s.helper(dir, "install", "--json")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	action := readPID(t, pidFile)
	for _, sig := range []os.Signal{os.Interrupt, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
		if err := cmd.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !alive(action) {
		t.Fatal("a ação acabou cedo demais para o teste valer")
	}
	other, otherOut, _ := s.helper(dir, "install", "--json")
	_ = other.Run()
	if env := envelope(t, otherOut.String()); other.ProcessState.ExitCode() != 1 ||
		env.Items[0].Detail != "outro devstack está rodando: comando install" {
		t.Errorf("com a ação rodando, o outro install saiu %v: %s", other.ProcessState, otherOut)
	}
	wait(t, cmd)
	if alive(action) {
		t.Error("o install voltou com a ação viva")
	}
	env := envelope(t, out.String())
	if cmd.ProcessState.ExitCode() != 2 || len(env.Items) != 2 || env.Items[1].State != domain.ItemUnverified {
		t.Errorf("%v %s", cmd.ProcessState, out)
	}
	if strings.Count(errb.String(), "esperando a ação") != 1 {
		t.Errorf("stderr = %q, quer um aviso", errb)
	}
	// O recurso ficou no host: o próximo install só confere, e a origem é "criado".
	next, nextOut, nextErr := s.helper(dir, "install", "--json")
	if err := next.Run(); err != nil || nextErr.Len() != 0 ||
		envelope(t, nextOut.String()).Items[1].Data["changed"] != "false" {
		t.Errorf("de novo: %v %s %s", err, nextOut, nextErr)
	}
	origins, err := os.ReadFile(filepath.Join(s.state, "devstack", "origins.json"))
	if err != nil || !strings.Contains(string(origins), `"origin": "created"`) {
		t.Errorf("origens = %s %v", origins, err)
	}
}

// Só o install monta Applier; o fakeFactory entra em pânico se alguém montar.
func TestSoOInstallMontaApplier(t *testing.T) {
	for _, c := range commands() {
		mounted := func() (yes bool) {
			defer func() { yes = recover() != nil }()
			inv := invocation{}
			if err := prepare(c, []factory{fakeFactory(domain.KindFile, "ls")}, &inv, readEnvironment(testEnv(t))); err != nil {
				t.Fatal(err)
			}
			return false
		}()
		if mounted != (c.name == domain.CommandInstall) {
			t.Errorf("%s montou Applier: %v", c.name, mounted)
		}
	}
}

// slowWriter demora a escrever.
type slowWriter struct{ bytes.Buffer }

func (w *slowWriter) Write(p []byte) (int, error) {
	time.Sleep(100 * time.Millisecond)
	return w.Buffer.Write(p)
}

// O processo não termina antes de o aviso de interrupção sair inteiro.
func TestInstallEsperaOAviso(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var errb slowWriter
	wait := onInterrupt(ctx, command{applies: true}, func() {}, &errb)
	cancel()
	wait()
	if !strings.Contains(errb.String(), "esperando a ação") {
		t.Errorf("stderr = %q, quer o aviso", errb.String())
	}
}
