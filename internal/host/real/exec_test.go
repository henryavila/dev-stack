//go:build unix

package real_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// toolDir devolve uma pasta só com links para os programas pedidos.
func toolDir(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// writeProgram grava um script executável. A trava impede um fork de outro
// teste no meio da escrita: o filho seguraria o arquivo aberto, e rodá-lo
// daria "text file busy".
func writeProgram(t *testing.T, path, body string) {
	t.Helper()
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func shell(script string) host.Call {
	return host.Call{Argv: []string{"sh", "-c", script}, Limit: 20 * time.Second}
}

func missing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s existe (%v): um processo rodou", path, err)
	}
}

// TestExecContrato roda a mesma tabela contra o fake e o real (ADR 0026).
func TestExecContrato(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	mark := filepath.Join(t.TempDir(), "rodou")
	noLimit, negative, both := shell("echo x > "+mark), shell("echo x > "+mark), shell("echo x > "+mark)
	noLimit.Limit, negative.Limit, both.Limit = 0, -time.Second, 0
	cases := []struct {
		name string
		ctx  context.Context
		call host.Call
		want host.Result
		err  error
	}{
		{"saidas_separadas", context.Background(), shell("echo a; echo b >&2"),
			host.Result{Stdout: []byte("a\n"), Stderr: []byte("b\n")}, nil},
		{"codigo_nao_e_erro", context.Background(), shell("echo a; echo b >&2; exit 3"),
			host.Result{Code: 3, Stdout: []byte("a\n"), Stderr: []byte("b\n")}, nil},
		{"sem_limite", context.Background(), noLimit, host.Result{}, host.ErrNoLimit},
		{"limite_negativo", context.Background(), negative, host.Result{}, host.ErrNoLimit},
		{"cancelado", cancelled, shell("echo x > " + mark), host.Result{}, context.Canceled},
		{"sem_limite_e_cancelado", cancelled, both, host.Result{}, host.ErrNoLimit},
	}
	for _, c := range cases {
		impls := map[string]host.Exec{
			"fake": testkit.NewExec([]testkit.Step{{Call: c.call, Result: c.want, Err: c.err}}),
			"real": real.NewExec([]string{"PATH=" + toolDir(t, "sh")}),
		}
		for name, e := range impls {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				res, err := e.Run(c.ctx, c.call)
				if !errors.Is(err, c.err) || !reflect.DeepEqual(res, c.want) {
					t.Errorf("= %+v, %v; quer %+v, %v", res, err, c.want, c.err)
				}
				missing(t, mark)
			})
		}
	}
}

func TestExecEntrada(t *testing.T) {
	t.Setenv("DEVSTACK_VAZOU", "do processo")
	tools := toolDir(t, "sh", "cat")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	in, closed, inDir, env := shell("cat"), shell("cat; echo fim"), shell("pwd -P"), shell(`echo "$A $B"`)
	in.Stdin, inDir.Dir, env.Env = []byte("entrada"), dir, []string{"B=chamada"}
	argv0 := shell(`echo "$0"`)
	empty := shell(`echo "${DEVSTACK_VAZOU-ausente}"`)
	empty.Argv[0] = filepath.Join(tools, "sh")
	base := []string{"PATH=" + tools, "A=base", "B=base"}
	cases := []struct {
		name string
		env  []string
		call host.Call
		want string
	}{
		{"stdin", base, in, "entrada"},
		{"stdin_nil_fecha", base, closed, "fim\n"},
		{"pasta", base, inDir, dir + "\n"},
		{"env_por_cima_da_base", base, env, "base chamada\n"},
		{"argv0_e_o_nome", base, argv0, "sh\n"},
		{"ambiente_do_processo_nao_vaza", nil, empty, "ausente\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := real.NewExec(c.env).Run(context.Background(), c.call)
			if err != nil || res.Code != 0 || string(res.Stdout) != c.want {
				t.Errorf("= %+v (%q), %v; quer %q", res, res.Stdout, err, c.want)
			}
		})
	}
}

// TestExecPrograma prova de onde sai o programa. A pasta atual tem um "so-aqui"
// e um "bin/so-bin", que nenhum caso pode rodar.
func TestExecPrograma(t *testing.T) {
	first, second, cwd := t.TempDir(), t.TempDir(), t.TempDir()
	writeProgram(t, filepath.Join(first, "prog"), "echo primeiro")
	writeProgram(t, filepath.Join(second, "prog"), "echo segundo")
	writeProgram(t, filepath.Join(cwd, "so-aqui"), "echo pasta atual")
	if err := os.Mkdir(filepath.Join(cwd, "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeProgram(t, filepath.Join(cwd, "bin", "so-bin"), "echo pasta relativa")
	if err := os.WriteFile(filepath.Join(first, "sem-x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	writeProgram(t, filepath.Join(second, "sem-x"), "echo executavel")
	t.Chdir(cwd)
	path := "PATH=" + first + ":" + second
	cases := []struct {
		name string
		base []string
		env  []string
		argv []string
		want string // "" quer erro
	}{
		{"primeira_pasta", []string{path}, nil, []string{"prog"}, "primeiro\n"},
		{"pula_sem_permissao", []string{path}, nil, []string{"sem-x"}, "executavel\n"},
		{"ultimo_path_vence", []string{"PATH=" + first, "PATH=" + second}, nil, []string{"prog"}, "segundo\n"},
		{"env_nao_troca_o_programa", []string{"PATH=" + first}, []string{"PATH=" + second}, []string{"prog"}, "primeiro\n"},
		{"absoluto", nil, nil, []string{filepath.Join(second, "prog")}, "segundo\n"},
		{"path_do_processo_nao_vale", []string{path}, nil, []string{"sh"}, ""},
		{"componente_vazio", []string{"PATH=:" + first + ":"}, nil, []string{"so-aqui"}, ""},
		{"componente_ponto", []string{"PATH=.:./"}, nil, []string{"so-aqui"}, ""},
		{"componente_ponto_nao_vira_o_path_do_processo", []string{"PATH=.:"}, nil, []string{"sh", "-c", "echo x"}, ""},
		{"componente_relativo", []string{"PATH=bin"}, nil, []string{"so-bin"}, ""},
		{"sem_path", nil, nil, []string{"so-aqui"}, ""},
		{"caminho_relativo", []string{path}, nil, []string{"./so-aqui"}, ""},
		{"ponto_ponto", []string{path}, nil, []string{".."}, ""},
		{"argv_vazio", []string{path}, nil, nil, ""},
		{"nome_vazio", []string{path}, nil, []string{""}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			call := host.Call{Argv: c.argv, Env: c.env, Limit: 20 * time.Second}
			res, err := real.NewExec(c.base).Run(context.Background(), call)
			if string(res.Stdout) != c.want || (err != nil) != (c.want == "") {
				t.Errorf("= %q, %v; quer %q", res.Stdout, err, c.want)
			}
		})
	}
}

func TestExecProgramaErros(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	writeProgram(t, filepath.Join(first, "prog"), "echo primeiro")
	writeProgram(t, filepath.Join(second, "prog"), "echo segundo")
	t.Run("nao_achado", func(t *testing.T) {
		_, err := real.NewExec([]string{"PATH=" + first}).Run(context.Background(), shell("exit 0"))
		if !errors.Is(err, exec.ErrNotFound) {
			t.Errorf("erro = %v, quer exec.ErrNotFound", err)
		}
	})
	t.Run("cancelado_antes_de_procurar", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := real.NewExec(nil).Run(ctx, shell("exit 0")); !errors.Is(err, context.Canceled) {
			t.Errorf("erro = %v, quer context.Canceled", err)
		}
	})
	t.Run("ambiente_copiado", func(t *testing.T) {
		env := []string{"PATH=" + first}
		e := real.NewExec(env)
		env[0] = "PATH=" + second
		res, err := e.Run(context.Background(), host.Call{Argv: []string{"prog"}, Limit: 20 * time.Second})
		if err != nil || string(res.Stdout) != "primeiro\n" {
			t.Errorf("= %q, %v", res.Stdout, err)
		}
	})
}

// TestReadExecContrato confere cada recusa no fake e no real, na mesma ordem, e
// que nenhuma cria processo.
func TestReadExecContrato(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "rodou")
	base := shell("echo x > " + mark)
	with := func(change func(c *host.Call)) host.Call {
		c := base
		c.Argv = slices.Clone(base.Argv)
		change(&c)
		return c
	}
	decl := []domain.Observation{{Program: "sh", Prefix: []string{"-c"}, Limit: base.Limit}}
	other := func(c *host.Call) { c.Argv[1] = "-ec" }
	cases := []struct {
		name string
		call host.Call
		want error
	}{
		{"sem_limite_antes_de_root", with(func(c *host.Call) { c.Limit, c.Root = 0, true }), host.ErrNoLimit},
		{"root_antes_do_nao_declarado", with(func(c *host.Call) { c.Root = true; other(c) }), host.ErrRootDenied},
		{"nao_declarado_antes_do_limite", with(func(c *host.Call) { c.Limit++; other(c) }), host.ErrUndeclared},
		{"acima_do_declarado", with(func(c *host.Call) { c.Limit++ }), host.ErrOverLimit},
	}
	exe := real.NewExec([]string{"PATH=" + toolDir(t, "sh")})
	ports := map[string]host.ReadExec{
		"fake": testkit.NewExec(nil).Read(decl),
		"real": real.NewReadExec(exe, decl),
	}
	for name, port := range ports {
		for _, c := range cases {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				if _, err := port.Observe(context.Background(), c.call); !errors.Is(err, c.want) {
					t.Errorf("erro = %v, quer %v", err, c.want)
				}
				missing(t, mark)
			})
		}
	}
	t.Run("real/env_troca_o_path", func(t *testing.T) {
		call := with(func(c *host.Call) { c.Env = []string{"A=1", "PATH=" + t.TempDir()} })
		if _, err := ports["real"].Observe(context.Background(), call); !errors.Is(err, host.ErrUndeclared) {
			t.Errorf("erro = %v, quer ErrUndeclared", err)
		}
		missing(t, mark)
	})
	t.Run("real/declarado_roda", func(t *testing.T) {
		call := shell(`echo "$A"; exit 4`)
		call.Env = []string{"A=1"}
		res, err := ports["real"].Observe(context.Background(), call)
		if err != nil || res.Code != 4 || string(res.Stdout) != "1\n" {
			t.Errorf("= %+v, %v", res, err)
		}
	})
	t.Run("real/nao_escala", func(t *testing.T) {
		if _, ok := ports["real"].(host.Exec); ok {
			t.Error("NewReadExec devolveu um host.Exec")
		}
	})
}
