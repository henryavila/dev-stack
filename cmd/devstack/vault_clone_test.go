package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider/vault"
)

// emptyClone é uma máquina com o clone de um remoto vazio, que depois ganhou o
// cofre num ramo de outro nome.
func emptyClone(t *testing.T) (vaultMachine, string) {
	t.Helper()
	m := newVaultMachine(t)
	m.origin = m.root + "/vazio.git"
	m.repo = "file://" + m.origin
	m.git(t, m.root, "init", "-q", "--bare", m.origin)
	m.mustRefresh(t)
	return m, m.clone(t)
}

func (m vaultMachine) fill(t *testing.T) {
	t.Helper()
	m.git(t, m.work, "push", "-q", m.origin, "HEAD:refs/heads/outro")
	m.git(t, m.origin, "symbolic-ref", "HEAD", "refs/heads/outro")
}

// alone confere que só há o clone, com o cofre do remoto, em Data/vault.
func (m vaultMachine) alone(t *testing.T, clone string) {
	t.Helper()
	left, err := os.ReadDir(filepath.Dir(clone))
	if err != nil || len(left) != 1 {
		t.Errorf("Data/vault = %v, %v", left, err)
	}
	if fileText(t, clone+"/fixture-a.age") != fileText(t, m.work+"/fixture-a.age") {
		t.Error("o clone não tem o cofre")
	}
}

// O clone vazio espera o remoto ter commit, sem erro, e então é trocado.
func TestCofreRemotoVazio(t *testing.T) {
	m, clone := emptyClone(t)
	before, err := os.Stat(clone)
	if err != nil {
		t.Fatal(err)
	}
	same := func(when string) {
		t.Helper()
		m.mustRefresh(t)
		if after, err := os.Stat(clone); err != nil || !os.SameFile(before, after) {
			t.Errorf("%s: trocou o clone: %v", when, err)
		}
		gone(t, clone+".novo")
	}
	same("ainda vazio")
	m.git(t, m.work, "push", "-q", m.origin, "HEAD:refs/heads/outro")
	same("o ramo do HEAD do remoto não existe")
	m.fill(t)
	m.mustRefresh(t)
	m.alone(t, clone)
}

// O clone sem commit que tem qualquer coisa da pessoa não é trocado.
func TestCofreVazioComTrabalho(t *testing.T) {
	for name, mine := range map[string]func(m vaultMachine, clone string){
		"arquivo": func(_ vaultMachine, clone string) { putFile(t, clone+"/meu", "1") },
		"índice": func(m vaultMachine, clone string) {
			putFile(t, clone+"/meu", "1")
			m.git(t, clone, "add", "meu")
			if err := os.Remove(clone + "/meu"); err != nil {
				t.Fatal(err)
			}
		},
		"outro ramo": func(m vaultMachine, clone string) {
			m.git(t, clone, "commit", "-q", "--allow-empty", "-m", "meu")
			m.git(t, clone, "branch", "meu")
			m.git(t, clone, "update-ref", "-d", "HEAD")
		},
		"commit solto": func(m vaultMachine, clone string) {
			m.git(t, clone, "commit", "-q", "--allow-empty", "-m", "meu")
			m.git(t, clone, "checkout", "-q", "--detach")
			m.git(t, clone, "branch", "-D", "main")
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, clone := emptyClone(t)
			mine(m, clone)
			m.fill(t)
			before, err := os.Stat(clone)
			if err != nil {
				t.Fatal(err)
			}
			fails(t, m.refresh(), clone)
			if after, err := os.Stat(clone); err != nil || !os.SameFile(before, after) {
				t.Errorf("trocou o clone: %v", err)
			}
		})
	}
}

// stepExec chama step antes de cada programa, e quem devolve erro o impede.
type stepExec struct {
	host.Exec
	step func(argv string) error
}

func (e stepExec) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if err := e.step(strings.Join(c.Argv, " ")); err != nil {
		return host.Result{}, err
	}
	return e.Exec.Run(ctx, c)
}

func (m vaultMachine) refreshWith(step func(argv string) error) error {
	ports := m.ports()
	ports.Exec = stepExec{ports.Exec, step}
	return vault.NewVault(ports, nil).Refresh(context.Background(), m.repo)
}

// Se um git da conferência não roda, o clone não é dado por vazio.
func TestCofreVazioNaDuvida(t *testing.T) {
	for _, broken := range []string{"rev-parse", "for-each-ref", "ls-files"} {
		m, clone := emptyClone(t)
		m.fill(t)
		before, err := os.Stat(clone)
		if err != nil {
			t.Fatal(err)
		}
		_ = m.refreshWith(func(argv string) error {
			if strings.Contains(argv, broken) {
				return errors.New("não rodou")
			}
			return nil
		})
		if after, err := os.Stat(clone); err != nil || !os.SameFile(before, after) {
			t.Errorf("%s: trocou o clone: %v", broken, err)
		}
	}
}

// O que a pessoa salva durante a troca fica: antes da renomeação, no clone; depois,
// na pasta velha, com o caminho no erro.
func TestCofreVazioEditadoNoMeio(t *testing.T) {
	for when, kept := range map[string]string{" clone ": "", "rm -rf -- */.git": ".velho"} {
		t.Run(when, func(t *testing.T) {
			m, clone := emptyClone(t)
			m.fill(t)
			saved := false
			err := m.refreshWith(func(argv string) error {
				before, after, _ := strings.Cut(when, "*")
				if !saved && strings.Contains(argv, before) && strings.HasSuffix(argv, after) {
					saved = true
					putFile(t, clone+kept+"/meu", "1")
				}
				return nil
			})
			if !saved || fileText(t, clone+kept+"/meu") != "1" {
				t.Fatal("o arquivo da pessoa sumiu")
			}
			if kept != "" {
				fails(t, err, clone+kept, "guarde")
			}
			gone(t, clone+".novo")
		})
	}
}

// Morrer antes de qualquer passo da troca: sem rede, a vez seguinte tem um clone; com
// rede, tem o cofre, e nada sobra.
func TestCofreVazioQueda(t *testing.T) {
	dead := errors.New("morreu")
	for at := 1; ; at++ {
		m, clone := emptyClone(t)
		m.fill(t)
		n := 0
		err := m.refreshWith(func(string) error {
			if n++; n >= at {
				return dead
			}
			return nil
		})
		if err := os.Rename(m.origin, m.origin+".fora"); err != nil {
			t.Fatal(err)
		}
		if err := m.refresh(); err == nil {
			t.Error("atualizou sem o remoto")
		}
		if _, err := os.Stat(clone + "/.git/HEAD"); err != nil {
			t.Fatalf("morte %d: sem clone: %v", at, err)
		}
		gone(t, clone+".velho")
		if err := os.Rename(m.origin+".fora", m.origin); err != nil {
			t.Fatal(err)
		}
		m.mustRefresh(t)
		m.mustRefresh(t)
		m.alone(t, clone)
		if err == nil {
			if at < 8 {
				t.Errorf("só %d passos", at-1)
			}
			return
		}
	}
}

// O ramo que sumiu do remoto: nada é apagado, nem o que o git ignora, e o cofre do
// clone continua valendo.
func TestCofreRamoSumiu(t *testing.T) {
	m := newVaultMachine(t)
	m.mustRefresh(t)
	clone := m.clone(t)
	putFile(t, clone+"/.git/info/exclude", "rascunho\n")
	putFile(t, clone+"/rascunho", "1")
	age := fileText(t, clone+"/fixture-a.age")
	m.git(t, m.work, "checkout", "-qb", "outro")
	m.publish(t, "A=2\n")
	m.git(t, m.origin, "symbolic-ref", "HEAD", "refs/heads/outro")
	m.git(t, m.origin, "update-ref", "-d", "refs/heads/main")
	for range 2 {
		err := m.refresh()
		if !errors.Is(err, domain.ErrNeedsUser) {
			t.Errorf("erro = %v", err)
		}
		fails(t, err, clone, "main", "não existe mais no remoto", "não foi enviado", "devstack install")
	}
	if fileText(t, clone+"/rascunho") != "1" || fileText(t, clone+"/fixture-a.age") != age {
		t.Error("mexeu no clone")
	}
	dir := m.ignoredProject(t, "p", ".env\n")
	if err := m.apply(t, envItem(dir, m.repo)); err != nil || fileText(t, dir+"/.env") != "A=1\n" {
		t.Errorf("o cofre do clone não vale: %v", err)
	}
}

// Só é da pessoa o que os dois lados mudaram; o resto é a atualização que falhou.
func TestCofrePullRecusado(t *testing.T) {
	commit := func(m vaultMachine, clone string) {
		putFile(t, clone+"/local", "1")
		m.git(t, clone, "add", "-A")
		m.git(t, clone, "commit", "-qm", "local")
	}
	for name, spoil := range map[string]func(m vaultMachine, clone string){
		"só o remoto andou": func(m vaultMachine, clone string) {
			putFile(t, clone+"/fixture-a.age", "da pessoa")
			m.publish(t, "A=2\n")
		},
		"só o clone andou, sem remoto": func(m vaultMachine, clone string) {
			commit(m, clone)
			if err := os.Rename(m.origin, m.origin+".fora"); err != nil {
				t.Fatal(err)
			}
		},
		"commit solto": func(m vaultMachine, clone string) { m.git(t, clone, "checkout", "-q", "--detach") },
	} {
		t.Run(name, func(t *testing.T) {
			m := newVaultMachine(t)
			m.mustRefresh(t)
			clone := m.clone(t)
			spoil(m, clone)
			err := m.refresh()
			fails(t, err, clone, "não foi atualizado", "git pull")
			if errors.Is(err, domain.ErrNeedsUser) {
				t.Errorf("erro = %v", err)
			}
		})
	}
}
