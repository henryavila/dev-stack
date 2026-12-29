//go:build unix

package real_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// fakeSudo devolve um Exec cujo PATH só tem um sudo falso e os programas
// pedidos, e o arquivo em que o falso grava a pasta e o argv de cada chamada.
// O sudo de verdade não está ao alcance de nenhum teste.
func fakeSudo(t *testing.T, body string, tools ...string) (*real.Exec, string) {
	t.Helper()
	dir, log := toolDir(t, tools...), filepath.Join(t.TempDir(), "log")
	writeProgram(t, filepath.Join(dir, "sudo"),
		`{ pwd -P; printf '%s\n' "$@" .; } >> "$LOG"`+"\n"+body)
	return real.NewExec([]string{"PATH=" + dir, "LOG=" + log}), log
}

// calls devolve as chamadas gravadas: a pasta e o argv de cada uma.
func calls(t *testing.T, log string) [][]string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out [][]string
	for _, c := range strings.SplitAfter(string(data), "\n.\n") {
		if c != "" {
			out = append(out, strings.Split(strings.TrimSuffix(c, "\n.\n"), "\n"))
		}
	}
	return out
}

func rootCall(limit time.Duration, argv ...string) host.Call {
	return host.Call{Argv: argv, Limit: limit, Root: true}
}

// TestExecRootArgv confere o argv exato: ele é o contrato do ADR 0026, item 3.
func TestExecRootArgv(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		limit time.Duration
		secs  string
	}{
		{"exato", 3 * time.Second, "3s"},
		{"para_cima", 3*time.Second + 1, "4s"},
		{"menos_de_um", time.Millisecond * 900, "1s"},
		{"maior_possivel", 1<<63 - 1, "9223372037s"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, log := fakeSudo(t, `[ "$2" = true ] || echo saida`)
			call := rootCall(c.limit, "prog", "-n", "a b")
			call.Dir = dir
			res, err := e.Run(context.Background(), call)
			if err != nil || res.Code != 0 || string(res.Stdout) != "saida\n" {
				t.Fatalf("= %+v, %v", res, err)
			}
			got := calls(t, log)
			want := []string{dir, "-n", "--", "timeout", "--signal=TERM", "--kill-after=5s", c.secs, "prog", "-n", "a b"}
			if len(got) != 2 || !slices.Equal(got[0][1:], []string{"-n", "true"}) || !slices.Equal(got[1], want) {
				t.Errorf("chamadas = %q, quer a conferência e %q", got, want)
			}
		})
	}
}

func TestExecRootFim(t *testing.T) {
	withEnv := rootCall(20*time.Second, "prog")
	withEnv.Env = []string{"A=1"}
	call := rootCall(20*time.Second, "prog")
	generic := errors.New("qualquer erro")
	cases := []struct {
		name  string
		body  string
		call  host.Call
		code  int
		err   error
		calls int
	}{
		{"codigo_do_comando", `[ "$2" = true ] || exit 7`, call, 7, nil, 2},
		{"124_e_limite", `[ "$2" = true ] || exit 124`, call, 0, host.ErrLimit, 2},
		{"137_antes_do_limite", `[ "$2" = true ] || exit 137`, call, 137, nil, 2},
		{"sudo_pede_senha", `exit 1`, call, 0, host.ErrNoRoot, 1},
		{"env_recusado", ``, withEnv, 0, generic, 0},
		{"caminho_relativo", ``, rootCall(time.Second, "./prog"), 0, generic, 0},
		{"sem_programa", ``, rootCall(time.Second), 0, generic, 0},
		{"programa_vazio", ``, rootCall(time.Second, ""), 0, generic, 0},
		{"folga_sobre_o_timeout", `[ "$2" = true ] || { sleep 0.6; exit 7; }`,
			rootCall(300*time.Millisecond, "prog"), 7, nil, 2},
		{"sem_limite", ``, rootCall(0, "prog"), 0, host.ErrNoLimit, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, log := fakeSudo(t, c.body, "sleep")
			res, err := e.Run(context.Background(), c.call)
			if c.err == generic {
				if err == nil {
					t.Error("erro = nil, quer recusa")
				}
			} else if !errors.Is(err, c.err) {
				t.Errorf("erro = %v, quer %v", err, c.err)
			}
			if got := calls(t, log); res.Code != c.code || len(got) != c.calls {
				t.Errorf("código %d e chamadas %q; quer %d e %d", res.Code, got, c.code, c.calls)
			}
		})
	}
	t.Run("sem_sudo", func(t *testing.T) {
		e := real.NewExec([]string{"PATH=" + t.TempDir()})
		if _, err := e.Run(context.Background(), call); !errors.Is(err, host.ErrNoRoot) {
			t.Errorf("erro = %v, quer ErrNoRoot", err)
		}
	})
}

// TestExecRootNaoRodou prova que o 125, o 126 e o 127 de uma chamada de root
// são erro, com o código e o stderr no Result: o timeout os usa para dizer que
// não rodou. Sem root, são só o código do comando.
func TestExecRootNaoRodou(t *testing.T) {
	for _, code := range []int{125, 126, 127} {
		body := fmt.Sprintf(`[ "$2" = true ] && exit 0; echo motivo >&2; exit %d`, code)
		e, _ := fakeSudo(t, body, "sh")
		res, err := e.Run(context.Background(), rootCall(20*time.Second, "prog"))
		if err == nil || res.Code != code || string(res.Stderr) != "motivo\n" {
			t.Errorf("root %d: %+v, %v; quer erro com o código e o stderr", code, res, err)
		}
		res, err = e.Run(context.Background(), shell(fmt.Sprintf("exit %d", code)))
		if err != nil || res.Code != code {
			t.Errorf("comum %d: %+v, %v; quer só o código", code, res, err)
		}
	}
	t.Run("timeout_real", func(t *testing.T) {
		e, _ := fakeSudo(t, `[ "$2" = true ] && exit 0; shift 2; exec "$@"`, "timeout")
		res, err := e.Run(context.Background(), rootCall(20*time.Second, "devstack-nao-existe"))
		if err == nil || res.Code != 127 {
			t.Errorf("= %+v, %v; quer erro com 127", res, err)
		}
	})
}

// TestExecNomeRecusado prova que o programa que viraria opção ou variável é
// recusado sem criar processo.
func TestExecNomeRecusado(t *testing.T) {
	cases := []struct {
		name string
		root bool
	}{
		{"--help", true}, {"-x", true}, {"A=1", true}, {"/x/A=1", true}, {"-x", false},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s_root_%v", c.name, c.root), func(t *testing.T) {
			e, log := fakeSudo(t, "")
			call := rootCall(20*time.Second, c.name)
			call.Root = c.root
			_, err := e.Run(context.Background(), call)
			if err == nil || errors.Is(err, exec.ErrNotFound) || len(calls(t, log)) != 0 {
				t.Errorf("erro = %v, chamadas = %q; quer recusa antes de procurar", err, calls(t, log))
			}
		})
	}
	t.Run("igual_sem_root_vale", func(t *testing.T) {
		dir := t.TempDir()
		writeProgram(t, filepath.Join(dir, "a=b"), "echo rodou")
		res, err := real.NewExec([]string{"PATH=" + dir}).Run(context.Background(),
			host.Call{Argv: []string{"a=b"}, Limit: 20 * time.Second})
		if err != nil || string(res.Stdout) != "rodou\n" {
			t.Errorf("= %q, %v", res.Stdout, err)
		}
	})
}

// TestExecRecusaContrato: o fake recusa os mesmos nomes que o real e trata do
// mesmo jeito o código de root que diz que o comando não rodou (ADR 0026).
func TestExecRecusaContrato(t *testing.T) {
	plain := host.Call{Argv: []string{"-x"}, Limit: 20 * time.Second}
	common := shell("echo saida; echo motivo >&2; exit 127")
	root := rootCall(20*time.Second, "prog")
	said := func(code int) host.Result {
		return host.Result{Code: code, Stdout: []byte("saida\n"), Stderr: []byte("motivo\n")}
	}
	cases := []struct {
		name string
		call host.Call
		want host.Result // o zero quer recusa antes de procurar o programa
		fail bool
	}{
		{"opcao", rootCall(20*time.Second, "-x"), host.Result{}, true},
		{"opcao_sem_root", plain, host.Result{}, true},
		{"variavel", rootCall(20*time.Second, "A=1"), host.Result{}, true},
		{"nao_rodou_125", root, said(125), true},
		{"nao_rodou_126", root, said(126), true},
		{"nao_rodou_127", root, said(127), true},
		{"rodou_128", root, said(128), false},
		{"comum_127", common, said(127), false},
	}
	for _, c := range cases {
		sudo, _ := fakeSudo(t, fmt.Sprintf(`[ "$2" = true ] && exit 0; echo saida; echo motivo >&2; exit %d`, c.want.Code))
		if !c.call.Root {
			sudo = real.NewExec([]string{"PATH=" + toolDir(t, "sh")})
		}
		fake := testkit.NewExec([]testkit.Step{{Call: c.call, Result: c.want}})
		for name, e := range map[string]host.Exec{"fake": fake, "real": sudo} {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				res, err := e.Run(context.Background(), c.call)
				if (err != nil) != c.fail || !reflect.DeepEqual(res, c.want) {
					t.Errorf("= %+v, %v; quer %+v e erro %v", res, err, c.want, c.fail)
				}
			})
		}
	}
}

// TestExecRootCancelado cancela com o timeout de verdade, sem root, atrás do sudo
// falso. Na conferência, o comando não roda. Com ele rodando, nenhum sinal chega:
// ele acaba sozinho, ou pelo timeout no limite, e só então o Run volta.
func TestExecRootCancelado(t *testing.T) {
	t.Parallel()
	const works = `trap 'echo sinal >> "$OUT"' TERM; echo começo >> "$OUT"; sleep 0.5; sleep 0.5; echo fim >> "$OUT"`
	cases := []struct {
		name   string
		probe  string
		script string
		calls  int // a chamada em que o cancelamento chega
		said   string
	}{
		{"na_conferencia", "sleep 1; exit 0", works, 1, ""},
		{"no_comando", "exit 0", works, 2, "começo\nfim\n"},
		{"timeout_encerra", "exit 0", `trap 'echo sinal >> "$OUT"; exit 0' TERM; echo começo >> "$OUT"; while :; do sleep 0.05; done`, 2, "começo\nsinal\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "saida")
			said := func() string { data, _ := os.ReadFile(out); return string(data) }
			e, log := fakeSudo(t, `if [ "$2" = true ]; then `+c.probe+`; fi; shift 2; OUT="`+out+`" exec "$@"`, "sh", "sleep", "timeout")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() {
				waitUntil(10*time.Second, func() bool { return len(calls(t, log)) == c.calls && (c.calls == 1 || said() != "") })
				cancel()
			}()
			_, err := e.Run(ctx, rootCall(3*time.Second, "sh", "-c", c.script))
			if !errors.Is(err, context.Canceled) || errors.Is(err, host.ErrNoRoot) {
				t.Errorf("erro = %v, quer só context.Canceled", err)
			}
			if got := calls(t, log); len(got) != c.calls || said() != c.said {
				t.Errorf("chamadas = %q, saída = %q; quer %d e %q", got, said(), c.calls, c.said)
			}
		})
	}
}

// TestExecRootTimeout roda o timeout de verdade, sem root, atrás do sudo falso:
// também o comando que ignora o SIGTERM, que sai 137, é limite.
func TestExecRootTimeout(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		script string
		pids   int
	}{
		{"morre_no_term", child, 2},
		{"ignora_term", `trap "" TERM; echo $$ >> "$PIDS"; exec sleep 300`, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := newTree(t, c.pids)
			e, _ := fakeSudo(t, `[ "$2" = true ] && exit 0; shift 2; PIDS="`+p.file+`" exec "$@"`,
				"sh", "sleep", "timeout")
			_, err := e.Run(context.Background(), rootCall(2*time.Second, "sh", "-c", c.script))
			if !errors.Is(err, host.ErrLimit) {
				t.Errorf("erro = %v, quer ErrLimit", err)
			}
			p.checkDead(t)
		})
	}
}
