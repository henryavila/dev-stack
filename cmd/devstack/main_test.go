package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/ui/cli"
)

func TestRunJSON(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"version", "--json"}, &out, &errb)
	if code != domain.ExitOK {
		t.Fatalf("código = %d, quer %d", code, domain.ExitOK)
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, quer vazio", errb.String())
	}
	if n := strings.Count(out.String(), "\n"); n != 1 {
		t.Errorf("stdout tem %d linhas, quer 1: %q", n, out.String())
	}
	var env cli.Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("stdout não é JSON válido: %v\n%s", err, out.String())
	}
	if env.Schema != 1 {
		t.Errorf("Schema = %d, quer 1", env.Schema)
	}
	if env.Command != string(domain.CommandVersion) {
		t.Errorf("Command = %q, quer %q", env.Command, domain.CommandVersion)
	}
	if len(env.Items) != 1 {
		t.Fatalf("itens = %d, quer 1", len(env.Items))
	}
	it := env.Items[0]
	if it.ID != "version" || it.State != domain.ItemOK {
		t.Errorf("item = %+v, quer id version em ok", it)
	}
}

func TestRunTexto(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"version"}, &out, &errb)
	if code != domain.ExitOK {
		t.Fatalf("código = %d, quer %d", code, domain.ExitOK)
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, quer vazio", errb.String())
	}
	if !strings.HasPrefix(out.String(), "ok devstack") {
		t.Errorf("stdout = %q, quer começar por %q", out.String(), "ok devstack")
	}
}

func TestRunUso(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"sem_argumento", nil},
		{"comando_desconhecido", []string{"versao"}},
		{"flag_desconhecida", []string{"version", "--nada"}},
		{"argumento_sobrando", []string{"version", "extra"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := run(c.args, &out, &errb)
			if code != domain.ExitIncomplete {
				t.Errorf("código = %d, quer %d", code, domain.ExitIncomplete)
			}
			if out.Len() != 0 {
				t.Errorf("stdout = %q, quer vazio", out.String())
			}
			if errb.Len() == 0 {
				t.Error("stderr vazio, quer mensagem")
			}
		})
	}
}

// escritaFalha é um io.Writer que sempre devolve erro.
type escritaFalha struct{}

func (escritaFalha) Write([]byte) (int, error) {
	return 0, errors.New("falha de escrita")
}

func TestRunErroDeEscrita(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"json", []string{"version", "--json"}},
		{"texto", []string{"version"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errb bytes.Buffer
			code := run(c.args, escritaFalha{}, &errb)
			if code != domain.ExitIncomplete {
				t.Errorf("código = %d, quer %d", code, domain.ExitIncomplete)
			}
			if errb.Len() == 0 {
				t.Error("stderr vazio, quer mensagem")
			}
		})
	}
}

// escritaPanico é um io.Writer cujo Write entra em pânico.
type escritaPanico struct{}

func (escritaPanico) Write([]byte) (int, error) {
	panic("pânico no stdout")
}

func TestRunPanico(t *testing.T) {
	var errb bytes.Buffer
	code := run([]string{"version", "--json"}, escritaPanico{}, &errb)
	if code != domain.ExitIncomplete {
		t.Errorf("código = %d, quer %d", code, domain.ExitIncomplete)
	}
	if !strings.Contains(errb.String(), "pânico no stdout") {
		t.Errorf("stderr = %q, quer a mensagem do pânico", errb.String())
	}
}

func TestProvidersVazio(t *testing.T) {
	if got := len(providers()); got != 0 {
		t.Errorf("providers() tem %d itens, quer 0", got)
	}
	for _, f := range providers() {
		_ = f.describe
		_ = f.newObserver
		_ = f.newApplier
	}
}

// runBinary roda o binário compilado e devolve código, stdout e stderr.
func runBinary(t *testing.T, bin string, args []string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("processo falhou: %v\nstderr: %s", err, errb.String())
		}
	}
	return cmd.ProcessState.ExitCode(), out.String(), errb.String()
}

// checkEnvelopeJSON confere que a saída é o documento schema 1 do version.
func checkEnvelopeJSON(t *testing.T, out string) {
	t.Helper()
	var env cli.Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout não é JSON válido: %v\n%s", err, out)
	}
	if env.Schema != 1 || env.Command != string(domain.CommandVersion) {
		t.Errorf("envelope = %+v, quer schema 1 com command version", env)
	}
	if len(env.Items) != 1 || env.Items[0].ID != "version" || env.Items[0].State != domain.ItemOK {
		t.Errorf("itens = %+v, quer um item version em ok", env.Items)
	}
}

func TestBinarioReal(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "devstack")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cases := []struct {
		name     string
		args     []string
		code     int
		wantJSON bool
		wantText bool
	}{
		{"json", []string{"version", "--json"}, int(domain.ExitOK), true, false},
		{"texto", []string{"version"}, int(domain.ExitOK), false, true},
		{"sem_argumento", nil, int(domain.ExitIncomplete), false, false},
		{"comando_desconhecido", []string{"nada"}, int(domain.ExitIncomplete), false, false},
		{"flag_desconhecida", []string{"version", "--nada"}, int(domain.ExitIncomplete), false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errb := runBinary(t, bin, c.args)
			if code != c.code {
				t.Errorf("código = %d, quer %d", code, c.code)
			}
			if c.code == int(domain.ExitIncomplete) {
				if out != "" {
					t.Errorf("stdout = %q, quer vazio", out)
				}
				if errb == "" {
					t.Error("stderr vazio, quer mensagem")
				}
				return
			}
			if errb != "" {
				t.Errorf("stderr = %q, quer vazio", errb)
			}
			if c.wantText && out == "" {
				t.Error("stdout vazio, quer texto")
			}
			if c.wantJSON {
				checkEnvelopeJSON(t, out)
			}
		})
	}
}
