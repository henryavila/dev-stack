//go:build e2e

package suite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/testkit"
)

type envelopeItem struct {
	ID     string            `json:"id"`
	State  domain.ItemState  `json:"state"`
	Detail string            `json:"detail"`
	Hint   string            `json:"hint"`
	Data   map[string]string `json:"data"`
}

type envelope struct {
	Schema  int             `json:"schema"`
	Command string          `json:"command"`
	Exit    domain.ExitCode `json:"exit"`
	Items   []envelopeItem  `json:"items"`
}

func containerCases() []e2eCase {
	return []e2eCase{
		{name: "version_json", run: caseVersionJSON},
		{name: "comando_desconhecido", run: caseUnknownCommand},
		{name: "fixture_real_fs", run: caseFixtureRealFS},
		{name: "writefile_disco_cheio", run: caseWriteFileDiskFull},
		{name: "unit_de_usuario", run: caseUserUnit},
		{name: "bwrap", run: caseBwrap},
		{name: "sudo_negado", run: caseSudoDenied},
	}
}

func caseVersionJSON(t *testing.T, env suiteEnv) {
	t.Helper()
	code, out, errb := runCmd(t, env.binary, "version", "--json")
	if code != int(domain.ExitOK) {
		t.Fatalf("version --json: código %d, quer %d; stderr %q", code, domain.ExitOK, errb)
	}
	if errb != "" {
		t.Fatalf("version --json: stderr = %q, quer vazio", errb)
	}
	var doc envelope
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("version --json: saída não é JSON: %v\n%s", err, out)
	}
	if doc.Schema != 1 {
		t.Fatalf("version --json: schema = %d, quer 1", doc.Schema)
	}
	if doc.Command != string(domain.CommandVersion) {
		t.Fatalf("version --json: command = %q, quer %q", doc.Command, domain.CommandVersion)
	}
	if doc.Exit != domain.ExitOK {
		t.Fatalf("version --json: exit = %d, quer %d", doc.Exit, domain.ExitOK)
	}
	if len(doc.Items) != 1 {
		t.Fatalf("version --json: itens = %d, quer 1", len(doc.Items))
	}
	item := doc.Items[0]
	if item.ID != "version" || item.State != domain.ItemOK {
		t.Fatalf("version --json: item = %+v, quer version em %q", item, domain.ItemOK)
	}
	if item.Data["revision"] == "" {
		t.Fatal("version --json: revision ausente no data do item version")
	}
}

func caseUnknownCommand(t *testing.T, env suiteEnv) {
	t.Helper()
	code, out, errb := runCmd(t, env.binary, "comando-inexistente")
	if code != int(domain.ExitIncomplete) {
		t.Fatalf("comando desconhecido: código %d, quer %d", code, domain.ExitIncomplete)
	}
	if out != "" {
		t.Fatalf("comando desconhecido: stdout = %q, quer vazio", out)
	}
	if errb == "" {
		t.Fatal("comando desconhecido: stderr vazio, quer mensagem")
	}
}

func caseFixtureRealFS(t *testing.T, _ suiteEnv) {
	t.Helper()
	dir := t.TempDir()
	sub := filepath.Join(dir, "devstack-fixture")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("criar pasta da fixture: %v", err)
	}
	t.Chdir(dir)
	beforeRoot := entryNames(t, dir)
	beforeSub := entryNames(t, sub)
	f := real.NewFS()
	c := testkit.FixtureCase()
	obs := c.NewObserver(host.ReadPorts{FS: f.ReadOnly()})
	ap := c.NewApplier(host.Ports{FS: f})
	ctx := context.Background()
	st, err := obs.Observe(ctx, c.Sample)
	if err != nil {
		t.Fatalf("Observe antes do create: %v", err)
	}
	if st.Exists {
		t.Fatal("Observe antes do create diz Exists")
	}
	create := domain.Action{Effect: domain.EffectCreate, Resource: c.Sample}
	if err := ap.Apply(ctx, create); err != nil {
		t.Fatalf("Apply create: %v", err)
	}
	st, err = obs.Observe(ctx, c.Sample)
	if err != nil {
		t.Fatalf("Observe depois do create: %v", err)
	}
	if !st.Exists || st.Spec["content"] != c.Sample.Spec["content"] {
		t.Fatalf("Observe depois do create = %+v, quer Exists com o conteúdo da fixture", st)
	}
	remove := domain.Action{Effect: domain.EffectDestructive, Resource: c.Sample}
	if err := ap.Apply(ctx, remove); err != nil {
		t.Fatalf("Apply destructive: %v", err)
	}
	st, err = obs.Observe(ctx, c.Sample)
	if err != nil {
		t.Fatalf("Observe depois de remover: %v", err)
	}
	if st.Exists {
		t.Fatal("Observe depois de remover ainda diz Exists")
	}
	if got := entryNames(t, dir); !slices.Equal(got, beforeRoot) {
		t.Fatalf("raiz depois = %q, quer %q", got, beforeRoot)
	}
	if got := entryNames(t, sub); !slices.Equal(got, beforeSub) {
		t.Fatalf("pasta depois = %q, quer %q", got, beforeSub)
	}
}

func caseWriteFileDiskFull(t *testing.T, env suiteEnv) {
	t.Helper()
	dir := env.diskFull
	dest := filepath.Join(dir, "alvo.txt")
	filler := filepath.Join(dir, "enchimento")
	removeIgnore(dest)
	removeIgnore(filler)
	t.Cleanup(func() {
		removeIgnore(dest)
		removeIgnore(filler)
	})
	if err := os.WriteFile(dest, []byte("antigo"), 0o640); err != nil {
		t.Fatalf("preparar arquivo antigo: %v", err)
	}
	if err := os.Chmod(dest, 0o640); err != nil {
		t.Fatalf("permissão do arquivo antigo: %v", err)
	}
	fillDisk(t, filler)
	before := entryNames(t, dir)
	err := real.NewFS().WriteFile(dest, bytes.Repeat([]byte("x"), 16*1024), 0o644)
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("WriteFile em disco cheio: erro = %v, quer ENOSPC", err)
	}
	after := entryNames(t, dir)
	if !slices.Equal(after, before) {
		t.Fatalf("pasta depois da falha = %q, quer %q (sobrou temporário?)", after, before)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ler arquivo antigo: %v", err)
	}
	if string(got) != "antigo" {
		t.Fatalf("arquivo antigo = %q, quer %q", got, "antigo")
	}
	st, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("stat arquivo antigo: %v", err)
	}
	if st.Mode().Perm() != 0o640 {
		t.Fatalf("permissão do arquivo antigo = %o, quer %o", st.Mode().Perm(), 0o640)
	}
}

func fillDisk(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatalf("abrir enchimento: %v", err)
	}
	chunk := bytes.Repeat([]byte{'x'}, 4096)
	for {
		if _, err = f.Write(chunk); err != nil {
			break
		}
	}
	if !errors.Is(err, syscall.ENOSPC) {
		_ = f.Close()
		t.Fatalf("encher tmpfs: erro = %v, quer ENOSPC", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("fechar enchimento: %v", err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat enchimento: %v", err)
	}
	if st.Size() > 4096 {
		if err := os.Truncate(path, st.Size()-4096); err != nil {
			t.Fatalf("liberar uma página do tmpfs: %v", err)
		}
	}
}

func removeIgnore(path string) {
	_ = os.Remove(path)
}

func caseUserUnit(t *testing.T, _ suiteEnv) {
	t.Helper()
	const unit = "devstack-e2e-fixture"
	stopUserUnit(unit)
	t.Cleanup(func() {
		stopUserUnit(unit)
	})
	code, out, errb := runCmd(t, "systemd-run", "--user", "--unit", unit, "sleep", "300")
	if code != 0 {
		t.Fatalf("systemd-run --user: código %d, stdout %q, stderr %q", code, out, errb)
	}
	if !waitUserUnitActive(unit) {
		t.Fatalf("unit de usuário %s não ficou active", unit)
	}
	time.Sleep(200 * time.Millisecond)
	code, out, errb = runCmd(t, "systemctl", "--user", "is-active", unit)
	if code != 0 || strings.TrimSpace(out) != "active" {
		t.Fatalf("unit de usuário depois de subir: código %d, estado %q, stderr %q", code, strings.TrimSpace(out), errb)
	}
}

func stopUserUnit(unit string) {
	_ = exec.Command("systemctl", "--user", "stop", unit).Run()
}

func waitUserUnitActive(unit string) bool {
	for i := 0; i < 50; i++ {
		cmd := exec.Command("systemctl", "--user", "is-active", unit)
		out, err := cmd.Output()
		if err == nil && strings.TrimSpace(string(out)) == "active" {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
