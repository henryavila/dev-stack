package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/henryavila/dev-stack/internal/ui/cli"
)

// built é o binário real, compilado uma vez.
type built struct{ dir, bin string }

// traps é a pasta das armadilhas da suíte.
func (b built) traps() string { return filepath.Join(b.dir, "armadilhas") }

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	if len(os.Args) > 2 && os.Args[1] == helperArg {
		return int(runWith(scriptedProviders(os.Args[2]), emptyAdapter(), os.Args[3:], os.Getenv, os.Stdout, os.Stderr))
	}
	dir, err := os.MkdirTemp("", "devstack-bin-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	b := built{dir: dir, bin: filepath.Join(dir, "devstack")}
	if out, err := exec.Command("go", "build", "-o", b.bin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n%s", err, out)
		return 1
	}
	binary(&b)
	// Só depois do go build, que usa o cache da pessoa.
	if err := awayFromHome(filepath.Join(dir, "casa")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return guarded(b.traps(), m.Run)
}

// binary guarda e devolve o binário do TestMain sem variável de pacote.
var binary = func() func(*built) built {
	var kept built
	return func(set *built) built {
		if set != nil {
			kept = *set
		}
		return kept
	}
}()

// sandbox é um HOME de mentira com um PATH de uma pasta só, a bin: o devstack
// que o teste abre não alcança nenhum programa da máquina, salvo os ligados
// ali por nome.
type sandbox struct {
	root, home, state, bin string
	env                    []string
}

func newSandbox(t *testing.T) sandbox {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := sandbox{root: root, home: filepath.Join(root, "home"), state: filepath.Join(root, "state"), bin: filepath.Join(root, "bin")}
	for _, dir := range []string{s.home, s.bin} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.link(t, "git")
	s.env = []string{
		"PATH=" + s.bin, "HOME=" + s.home, "XDG_STATE_HOME=" + s.state,
		"XDG_DATA_HOME=" + filepath.Join(root, "data"), "XDG_CACHE_HOME=" + filepath.Join(root, "cache"),
	}
	return s
}

// run roda o binário na pasta dir ("" é a raiz do sandbox).
func (s sandbox) run(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	cmd := exec.Command(binary(nil).bin, args...)
	cmd.Env, cmd.Dir = s.env, dir
	if dir == "" {
		cmd.Dir = s.root
	}
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("processo falhou: %v\nstderr: %s", err, errb.String())
	}
	return cmd.ProcessState.ExitCode(), out.String(), errb.String()
}

// project cria uma pasta de projeto com o devstack.toml dado.
func (s sandbox) project(t *testing.T, name, toml string) string {
	t.Helper()
	dir := filepath.Join(s.root, name)
	if err := os.MkdirAll(filepath.Join(dir, ".devstack"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".devstack", "devstack.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func (s sandbox) git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{
		"-c", "user.name=teste", "-c", "user.email=teste@example.com", "-c", "commit.gpgsign=false",
		"-c", "init.defaultBranch=main",
	}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + s.home}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func envelope(t *testing.T, out string) cli.Envelope {
	t.Helper()
	var env cli.Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout não é JSON válido: %v\n%q", err, out)
	}
	return env
}

// testEnv é o ambiente do run chamado no processo do teste.
func testEnv(t *testing.T) func(string) string {
	t.Helper()
	root := t.TempDir()
	env := map[string]string{"HOME": root, "XDG_STATE_HOME": filepath.Join(root, "state")}
	return func(name string) string { return env[name] }
}

// link liga programas inofensivos da máquina na bin do sandbox.
func (s sandbox) link(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(s.bin, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// program põe um script na bin do sandbox, no lugar do que houver com o nome.
func (s sandbox) program(t *testing.T, name, script string) {
	t.Helper()
	path := filepath.Join(s.bin, name)
	// Sem o Remove, a escrita seguiria a ligação até o programa da máquina.
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
}
