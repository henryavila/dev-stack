package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// lk é um atalho para outro/sub: "lk/.." é outro, e não a raiz do sandbox.
func linked(t *testing.T) sandbox {
	t.Helper()
	s := newSandbox(t)
	if err := os.MkdirAll(filepath.Join(s.root, "outro", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("outro/sub", filepath.Join(s.root, "lk")); err != nil {
		t.Fatal(err)
	}
	return s
}

// Caminho que o sistema não acha não vira outro, limpo pelo texto.
func TestBinarioCaminhoQueNaoExiste(t *testing.T) {
	s := linked(t)
	s.project(t, "p", goodTOML)
	for _, typed := range []string{"lk/../p", s.root + "/lk/../p", "nada/../p"} {
		for _, args := range [][]string{{"project", "add", typed}, {"validate", "--project", typed}} {
			code, out, errb := s.run(t, "", append(args, "--json")...)
			env := envelope(t, out)
			if code != 2 || errb != "" || len(env.Items) != 1 || env.Items[0].State != domain.ItemUnverified ||
				!strings.Contains(env.Items[0].Detail, typed) {
				t.Errorf("%q: %d %s %s", args, code, out, errb)
			}
		}
	}
	noState(t, s)
}

// O sistema não atravessa uma pasta sem permissão; o texto "np/../p" sim.
func TestBinarioPontoPontoSemPermissao(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("a permissão da pasta não vale para o root: rode o teste sem privilégio de root")
	}
	s := newSandbox(t)
	s.project(t, "p", goodTOML)
	np := filepath.Join(s.root, "np")
	if err := os.Mkdir(np, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(np, 0o755) })
	code, out, _ := s.run(t, "", "project", "add", "--json", "np/../p")
	if env := envelope(t, out); code != 2 || !strings.Contains(env.Items[0].Detail, "permission denied") {
		t.Errorf("%d %s, quer 2", code, out)
	}
	noState(t, s)
}

// O ".." depois de um atalho é do destino dele.
func TestBinarioAtalhoEPontoPonto(t *testing.T) {
	s := linked(t)
	s.project(t, ".", goodTOML)
	s.project(t, "outro", strings.Replace(goodTOML, "fixture-a", "fixture-b", 1))
	code, out, _ := s.run(t, "", "validate", "--json", "--project", "lk/..")
	if env := envelope(t, out); code != 0 || env.Items[0].Data["project"] != "fixture-b" {
		t.Errorf("%d %s, quer o projeto de outro/", code, out)
	}
}

// A versão do binário chega ao caso de uso.
func TestBinarioVersaoNaFaixa(t *testing.T) {
	s := newSandbox(t)
	s.project(t, "p", goodTOML+"devstack = \">=99\"\n")
	_, out, _ := s.run(t, "", "version", "--json")
	version := envelope(t, out).Items[0].Data["version"]
	_, out, _ = s.run(t, "", "validate", "--json", "--project", "p")
	if detail := envelope(t, out).Items[0].Detail; version == "" || !strings.Contains(detail, version) {
		t.Errorf("detalhe = %q, quer a versão %q", detail, version)
	}
}

// Um FIFO no lugar do devstack.toml travaria a leitura para sempre.
func TestBinarioFIFO(t *testing.T) {
	s := newSandbox(t)
	dir := s.project(t, "p", goodTOML)
	toml := filepath.Join(dir, ".devstack", "devstack.toml")
	if err := os.Remove(toml); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("mkfifo", toml).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v\n%s", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary(nil).bin, "validate", "--project", dir)
	cmd.Env = s.env
	out, _ := cmd.Output()
	if code := cmd.ProcessState.ExitCode(); code != 2 || !strings.Contains(string(out), "arquivo comum") {
		t.Errorf("%v %q, quer 2 sem ler o FIFO", cmd.ProcessState, out)
	}
}

// A lista do ambiente dos processos é fechada (ADR 0026, item 8), e o PATH
// começa pela pasta bin do devstack.
func TestAmbienteDosProcessos(t *testing.T) {
	rest := []string{"XDG_CACHE_HOME=v-XDG_CACHE_HOME", "USER=v-USER", "LANG=v-LANG", "LC_ALL=C.UTF-8"}
	cases := []struct {
		name, home, data, path string
		want                   []string
	}{
		{"xdg", "/h", "/d", "/usr-bin", []string{
			"PATH=/d/devstack/bin:/usr-bin", "HOME=/h", "XDG_STATE_HOME=v-XDG_STATE_HOME", "XDG_DATA_HOME=/d"}},
		{"padrao", "/h", "", "/usr-bin", []string{
			"PATH=/h/.local/share/devstack/bin:/usr-bin", "HOME=/h", "XDG_STATE_HOME=v-XDG_STATE_HOME"}},
		{"sem_path", "/h", "/d", "", []string{
			"PATH=/d/devstack/bin", "HOME=/h", "XDG_STATE_HOME=v-XDG_STATE_HOME", "XDG_DATA_HOME=/d"}},
	}
	for _, c := range cases {
		set := map[string]string{"HOME": c.home, "XDG_DATA_HOME": c.data, "PATH": c.path}
		got := readEnvironment(func(name string) string {
			if v, ok := set[name]; ok {
				return v
			}
			return "v-" + name
		}).execEnv()
		if want := slices.Concat(c.want, rest); !slices.Equal(got, want) {
			t.Errorf("%s: ambiente = %q, quer %q", c.name, got, want)
		}
	}
}

// sleepingGit põe no PATH um git que grava o próprio pid e dorme.
func sleepingGit(t *testing.T, s *sandbox, prelude string) (pidFile string) {
	t.Helper()
	bin := filepath.Join(s.root, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	pidFile = filepath.Join(s.root, "git.pid")
	script := "#!/bin/sh\n" + prelude + "echo $$ > " + pidFile + ".tmp\n" +
		"mv " + pidFile + ".tmp " + pidFile + "\nexec sleep 60\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s.env = append(s.env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return pidFile
}

// waitFor espera cond por até 10 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for range 1000 {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("esperei %s por 10 s", what)
}

// readPID espera o git falso dizer o pid dele, e o encerra no fim do teste.
func readPID(t *testing.T, pidFile string) *os.Process {
	t.Helper()
	var proc *os.Process
	waitFor(t, "o git", func() bool {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			return false
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		proc, err = os.FindProcess(pid)
		return err == nil
	})
	t.Cleanup(func() {
		if alive(proc) {
			_ = proc.Kill()
		}
	})
	return proc
}

func alive(p *os.Process) bool { return p.Signal(syscall.Signal(0)) == nil }

// startAdd começa um project add que fica preso no git.
func startAdd(t *testing.T, s sandbox) (*exec.Cmd, *bytes.Buffer) {
	t.Helper()
	s.project(t, "p", goodTOML)
	out := &bytes.Buffer{}
	cmd := exec.Command(binary(nil).bin, "project", "add", "--json", "p")
	cmd.Env, cmd.Dir, cmd.Stdout = s.env, s.root, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Depois do Wait, o Kill só devolve erro.
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	return cmd, out
}

// wait espera o fim do processo por até 20 s.
func wait(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatal("o devstack não terminou")
	}
}

// Ctrl-C chega só ao devstack: o git, noutro grupo, não pode sobrar.
func TestBinarioSinal(t *testing.T) {
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		s := newSandbox(t)
		pidFile := sleepingGit(t, &s, "")
		cmd, out := startAdd(t, s)
		git := readPID(t, pidFile)
		if err := cmd.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}
		wait(t, cmd)
		if code := cmd.ProcessState.ExitCode(); code != 2 {
			t.Fatalf("%v: %v %s, quer 2", sig, cmd.ProcessState, out)
		}
		if env := envelope(t, out.String()); env.Items[0].State != domain.ItemUnverified {
			t.Errorf("%v: %s", sig, out)
		}
		if alive(git) {
			t.Errorf("%v: o git ficou vivo", sig)
		}
		noState(t, s)
	}
}

// O segundo sinal não espera o git que ignora o SIGTERM.
func TestBinarioSegundoSinal(t *testing.T) {
	s := newSandbox(t)
	pidFile := sleepingGit(t, &s, "trap '' TERM\n")
	cmd, _ := startAdd(t, s)
	readPID(t, pidFile)
	done := make(chan struct{})
	go func() {
		// Repete: o primeiro só cancela; um dos seguintes acha o padrão.
		for {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	begin := time.Now()
	wait(t, cmd)
	close(done)
	// Sozinho, o primeiro sinal levaria os 5 s até o SIGKILL do git.
	if took := time.Since(begin); took > 3*time.Second || cmd.ProcessState.ExitCode() != -1 {
		t.Errorf("%v em %v, quer morrer pelo sinal na hora", cmd.ProcessState, took)
	}
}

// Sinal que chega com o comando já no fim também sai 2.
func TestInterrompido(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, errb bytes.Buffer
	c, _, _ := lookup([]string{"version"})
	code := execute(ctx, c, invocation{asJSON: true}, &out, &errb)
	if env := envelope(t, out.String()); code != domain.ExitIncomplete || len(env.Items) != 2 ||
		env.Items[1].State != domain.ItemUnverified {
		t.Errorf("%d %s", code, &out)
	}
	// O comando que já disse "não verificado" não ganha um segundo item.
	out.Reset()
	c.run = func(_ context.Context, _ invocation, emit func(domain.Event)) {
		emit(domain.Event{Kind: domain.EventItem, Item: domain.Item{ID: "x", State: domain.ItemUnverified}})
	}
	code = execute(ctx, c, invocation{asJSON: true}, &out, &errb)
	if env := envelope(t, out.String()); code != domain.ExitIncomplete || len(env.Items) != 1 {
		t.Errorf("%d %s, quer só o item do comando", code, &out)
	}
}

// signalOnWrite recebe um sinal enquanto a saída é escrita.
type signalOnWrite struct{ cancel context.CancelFunc }

func (s signalOnWrite) Write(p []byte) (int, error) {
	s.cancel()
	return len(p), nil
}

// Com --json, quem escreve é o Close: um sinal nessa hora também sai 2.
func TestInterrompidoNaEscrita(t *testing.T) {
	for _, asJSON := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		var errb bytes.Buffer
		c, _, _ := lookup([]string{"version"})
		code := execute(ctx, c, invocation{asJSON: asJSON}, signalOnWrite{cancel}, &errb)
		if code != domain.ExitIncomplete || asJSON && !strings.Contains(errb.String(), "interrompido") {
			t.Errorf("json %v: %d %q, quer 2", asJSON, code, &errb)
		}
	}
}

// Com "comando &" num script, o shell manda ignorar o SIGINT; ele continua
// ignorado.
func TestBinarioSIGINTIgnorado(t *testing.T) {
	s := newSandbox(t)
	pidFile := sleepingGit(t, &s, "")
	s.project(t, "p", goodTOML)
	cmd := exec.Command("sh", "-c", `trap '' INT; exec "$0" project add p`, binary(nil).bin)
	cmd.Env, cmd.Dir = s.env, s.root
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	git := readPID(t, pidFile)
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if !alive(git) {
		t.Error("o SIGINT ignorado encerrou o git")
	}
	// O SIGTERM continua valendo.
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	wait(t, cmd)
	if code := cmd.ProcessState.ExitCode(); code != 2 {
		t.Errorf("%v, quer 2", cmd.ProcessState)
	}
}
