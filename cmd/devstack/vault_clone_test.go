package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// O clone feito com o remoto vazio: publicado no mesmo ramo, o pull traz o cofre; em
// outro, quem decide é a pessoa, e nada é apagado nem trocado.
func TestCofreRemotoVazio(t *testing.T) {
	for _, branch := range []string{"main", "outro"} {
		t.Run(branch, func(t *testing.T) {
			m := newVaultMachine(t)
			m.origin = m.root + "/vazio.git"
			m.repo = "file://" + m.origin
			m.git(t, m.root, "init", "-q", "--bare", m.origin)
			m.mustRefresh(t)
			clone := m.clone(t)
			putFile(t, clone+"/meu", "1")
			before, err := os.Stat(clone)
			if err != nil {
				t.Fatal(err)
			}
			m.git(t, m.work, "push", "-q", m.origin, "HEAD:refs/heads/"+branch)
			m.git(t, m.origin, "symbolic-ref", "HEAD", "refs/heads/"+branch)
			for range 2 {
				err := m.refresh()
				if branch != "main" {
					if !errors.Is(err, domain.ErrNeedsUser) {
						t.Errorf("erro = %v", err)
					}
					fails(t, err, clone, "main", "não existe no remoto", "devstack install")
				} else if err != nil || fileText(t, clone+"/fixture-a.age") != fileText(t, m.work+"/fixture-a.age") {
					t.Errorf("o pull não trouxe o cofre: %v", err)
				}
			}
			after, err := os.Stat(clone)
			if err != nil || !os.SameFile(before, after) || fileText(t, clone+"/meu") != "1" {
				t.Errorf("mexeu no clone: %v", err)
			}
			if left, err := os.ReadDir(filepath.Dir(clone)); err != nil || len(left) != 1 {
				t.Errorf("Data/vault = %v, %v", left, err)
			}
		})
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
		fails(t, err, clone, "main", "não existe no remoto", "não foi enviado", "devstack install")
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
