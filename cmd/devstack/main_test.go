package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/ui/cli"
)

func TestRunJSON(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"version", "--json"}, testEnv(t), &out, &errb)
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
	code := run([]string{"version"}, testEnv(t), &out, &errb)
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
			code := run(c.args, testEnv(t), &out, &errb)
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
			code := run(c.args, testEnv(t), escritaFalha{}, &errb)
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
	code := run([]string{"version", "--json"}, testEnv(t), escritaPanico{}, &errb)
	if code != domain.ExitIncomplete {
		t.Errorf("código = %d, quer %d", code, domain.ExitIncomplete)
	}
	if !strings.Contains(errb.String(), "pânico no stdout") {
		t.Errorf("stderr = %q, quer a mensagem do pânico", errb.String())
	}
}

// Os providers do registro.
func TestProvidersRegistrados(t *testing.T) {
	got := map[domain.ResourceKind]bool{}
	for _, f := range providers() {
		got[f.describe().Kind] = true
	}
	want := map[domain.ResourceKind]bool{
		domain.KindPackage: true, domain.KindService: true, domain.KindCA: true, domain.KindSite: true, domain.KindTool: true,
		domain.KindVaultItem: true,
	}
	if !maps.Equal(got, want) {
		t.Errorf("providers() = %v, quer %v", got, want)
	}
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
			code, out, errb := newSandbox(t).run(t, "", c.args...)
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
