package vault

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	out      = home + "/copia.age"
	mine     = data + "/identity.txt"
	password = "senha-sentinela-91c2"
)

// disk é o FS do testkit que falha ao gravar em broken.
type disk struct {
	*testkit.FS
	broken string
	writes int
}

func (d *disk) WriteFile(name string, raw []byte, mode fs.FileMode) error {
	if name == d.broken {
		return errDead
	}
	d.writes++
	return d.FS.WriteFile(name, raw, mode)
}

func newIdentityDisk(t *testing.T) (*disk, provider.Identity) {
	t.Helper()
	d := &disk{FS: testkit.NewFS()}
	if err := d.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	return d, NewIdentity(host.Ports{FS: d, Data: data})
}

func pass(s string) domain.Secret { return domain.NewSecret([]byte(s)) }

func (d *disk) text(t *testing.T, name string) string {
	t.Helper()
	raw, err := d.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// clean confere que o erro não mostra a senha nem a chave privada.
func clean(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("sem erro")
	}
	// A forma da chave, que o seal cita, não é uma chave.
	text := strings.ReplaceAll(err.Error(), "AGE-SECRET-KEY-PQ-1…", "")
	for _, secret := range []string{password, "AGE-SECRET-KEY"} {
		if strings.Contains(text, secret) {
			t.Errorf("o erro mostra %q: %v", secret, err)
		}
	}
}

// New grava as duas cópias em 0600; a de fora abre com a senha noutra máquina.
func TestIdentityNewImport(t *testing.T) {
	d, id := newIdentityDisk(t)
	ctx := context.Background()
	public, err := id.New(ctx, out, pass(password), pass(password))
	if err != nil || !strings.HasPrefix(public, "age1pq1") {
		t.Fatalf("New = %.20q, %v", public, err)
	}
	for _, name := range []string{out, mine} {
		if info, err := d.Lstat(name); err != nil || info.Mode() != 0o600 {
			t.Errorf("%s: %v, %v", name, info, err)
		}
	}
	if strings.Contains(d.text(t, out), "AGE-SECRET-KEY") || !strings.HasPrefix(d.text(t, mine), "AGE-SECRET-KEY-PQ-1") {
		t.Error("a cópia de fora tem de ser cifrada, e a da máquina não")
	}
	if got, err := id.Show(ctx); err != nil || got != public {
		t.Errorf("Show = %.20q, %v", got, err)
	}
	other, second := newIdentityDisk(t)
	if err := other.WriteFile(out, []byte(d.text(t, out)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = second.Import(ctx, out, pass("outra"+password))
	clean(t, err)
	if other.text(t, mine) != "" {
		t.Error("a senha errada gravou a identidade")
	}
	if got, err := second.Import(ctx, out, pass(password)); err != nil || got != public {
		t.Errorf("Import = %.20q, %v", got, err)
	}
	if info, err := other.Lstat(mine); err != nil || info.Mode() != 0o600 || other.text(t, mine) != d.text(t, mine) {
		t.Errorf("identidade importada: %v, %v", info, err)
	}
}

// Nada é sobrescrito, e o que é recusado não grava nada.
func TestIdentityRefusals(t *testing.T) {
	ctx := context.Background()
	same := func(id provider.Identity, to string) error {
		_, err := id.New(ctx, to, pass(password), pass(password))
		return err
	}
	read := func(id provider.Identity) error {
		_, err := id.Import(ctx, out, pass(password))
		return err
	}
	for name, c := range map[string]struct {
		have map[string]string
		mode fs.FileMode
		do   func(provider.Identity) error
		says string
	}{
		"senhas diferentes": {do: func(id provider.Identity) error {
			_, err := id.New(ctx, out, pass(password), pass(password+"x"))
			return err
		}, says: "diferentes"},
		"new com identidade":    {have: map[string]string{mine: "a minha"}, do: func(id provider.Identity) error { return same(id, out) }, says: mine},
		"new sobre o out":       {have: map[string]string{out: "de outro"}, do: func(id provider.Identity) error { return same(id, out) }, says: out},
		"import com identidade": {have: map[string]string{mine: "a minha", out: "x"}, do: read, says: mine},
		"import de outra coisa": {have: map[string]string{out: "A=1\n"}, do: read, says: "identidade"},
		"import 0644":           {have: map[string]string{out: "x"}, mode: 0o644, do: read, says: "0600"},
		"import grande demais":  {have: map[string]string{out: strings.Repeat("x", 1<<20)}, do: read, says: "0600"},
		"import de pasta":       {do: func(id provider.Identity) error { _, err := id.Import(ctx, home, pass(password)); return err }, says: "0600"},
		"show sem identidade":   {do: func(id provider.Identity) error { _, err := id.Show(ctx); return err }, says: "não há"},
		"show de lixo":          {have: map[string]string{mine: "lixo " + password}, do: func(id provider.Identity) error { _, err := id.Show(ctx); return err }, says: "identidade"},
	} {
		t.Run(name, func(t *testing.T) {
			d, id := newIdentityDisk(t)
			if err := d.MkdirAll(data, 0o700); err != nil {
				t.Fatal(err)
			}
			mode := c.mode
			if mode == 0 {
				mode = 0o600
			}
			for file, text := range c.have {
				if err := d.WriteFile(file, []byte(text), mode); err != nil {
					t.Fatal(err)
				}
			}
			d.writes = 0
			err := c.do(id)
			clean(t, err)
			if d.writes != 0 { // nem uma cópia que depois seria apagada
				t.Errorf("a recusa gravou %d vezes", d.writes)
			}
			if !strings.Contains(err.Error(), c.says) {
				t.Errorf("erro = %v, quer %q", err, c.says)
			}
			if d.text(t, mine) != c.have[mine] || d.text(t, out) != c.have[out] {
				t.Errorf("os arquivos mudaram: %.30q e %.30q", d.text(t, mine), d.text(t, out))
			}
		})
	}
}

// O --out que é o próprio identity.txt não deixa a cópia cifrada no lugar dele.
func TestIdentityOutIsMine(t *testing.T) {
	d, id := newIdentityDisk(t)
	if err := d.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := id.New(context.Background(), mine, pass(password), pass(password))
	clean(t, err)
	if !strings.Contains(err.Error(), mine) || d.text(t, mine) != "" {
		t.Errorf("%v; ficaram %d bytes", err, len(d.text(t, mine)))
	}
}

// O link não é seguido no import, mesmo que aponte para um arquivo 0600.
func TestIdentityImportLink(t *testing.T) {
	d, id := newIdentityDisk(t)
	if _, err := id.New(context.Background(), out, pass(password), pass(password)); err != nil {
		t.Fatal(err)
	}
	if err := d.Remove(mine); err != nil {
		t.Fatal(err)
	}
	d.Symlink(out, home+"/atalho")
	_, err := id.Import(context.Background(), home+"/atalho", pass(password))
	clean(t, err)
	if d.text(t, mine) != "" {
		t.Error("importou através do link")
	}
}

// A queda entre as duas gravações deixa só a cópia cifrada: nunca há identidade
// em uso sem cópia. O contrário, a cópia que falha, não deixa nada.
func TestIdentityNewCrash(t *testing.T) {
	ctx := context.Background()
	for _, broken := range []string{out, mine} {
		d, id := newIdentityDisk(t)
		d.broken = broken
		_, err := id.New(ctx, out, pass(password), pass(password))
		clean(t, err)
		if !errors.Is(err, errDead) || d.text(t, mine) != "" || (d.text(t, out) != "") != (broken == mine) {
			t.Errorf("%s: %v; out de %d bytes", broken, err, len(d.text(t, out)))
		}
		if broken != mine {
			continue
		}
		if !strings.Contains(err.Error(), "devstack identity import") || !strings.Contains(err.Error(), out) {
			t.Errorf("o erro não diz como usar a cópia: %v", err)
		}
		d.broken = ""
		if _, err := id.Import(ctx, out, pass(password)); err != nil {
			t.Errorf("a cópia não serve: %v", err)
		}
	}
}

// Depois de um cancelamento nada é gravado.
func TestIdentityCanceled(t *testing.T) {
	d, id := newIdentityDisk(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := id.New(ctx, out, pass(password), pass(password))
	if !errors.Is(err, context.Canceled) || d.text(t, out) != "" || d.text(t, mine) != "" {
		t.Errorf("New = %v", err)
	}
}
