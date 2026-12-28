package app_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	passFile = "/p/senha"
	typed    = "senha-digitada-5d1e"
	publicID = "age1pq1qqqsyqcyq5rqwzqfpg9scrgwpugpzysnzs23v9ccrydpk8qarc0s"
)

// who é a identidade de mentira: anota o que foi chamado.
type who struct {
	calls  []string
	exists bool
	err    error
}

func (w *who) New(_ context.Context, out string, _, _ domain.Secret) (string, error) {
	w.calls = append(w.calls, "new "+out)
	return publicID, w.err
}

func (w *who) Import(_ context.Context, file string, _ domain.Secret) (string, error) {
	w.calls = append(w.calls, "import "+file)
	return publicID, w.err
}

func (w *who) Show(context.Context) (string, error) {
	if !w.exists {
		return "", fmt.Errorf("não há identidade: %w", fs.ErrNotExist)
	}
	return publicID, w.err
}

type run struct {
	name    string
	do      func(context.Context, app.Deps, string, func(domain.Event))
	asks    int
	command domain.Command
}

func verbs() []run {
	return []run{
		{"new", func(ctx context.Context, d app.Deps, pass string, emit func(domain.Event)) {
			app.IdentityNew(ctx, d, "/p/copia", pass, emit)
		}, 2, domain.CommandIdentityNew},
		{"import", func(ctx context.Context, d app.Deps, pass string, emit func(domain.Event)) {
			app.IdentityImport(ctx, d, "/p/copia", pass, emit)
		}, 1, domain.CommandIdentityImport},
	}
}

func identityDeps(t *testing.T, id *who, answers ...string) (world, app.Deps) {
	t.Helper()
	w := newWorld(t, nil)
	d := app.Deps{ReadDeps: w.deps(), Identity: id, Prompt: testkit.NewPrompt(answers...)}
	return w, d
}

func shown(t *testing.T, got []domain.Item) domain.Item {
	t.Helper()
	text := fmt.Sprintf("%+v", got)
	if len(got) != 1 || strings.Contains(text, typed) {
		t.Fatalf("itens = %s", text)
	}
	return got[0]
}

// O new pergunta duas vezes e o import uma; sem terminal e sem arquivo, é action.
func TestIdentityPrompt(t *testing.T) {
	for _, v := range verbs() {
		t.Run(v.name, func(t *testing.T) {
			for asked := range 3 {
				id := &who{}
				_, d := identityDeps(t, id, slices.Repeat([]string{typed}, asked)...)
				it := shown(t, items(func(emit func(domain.Event)) { v.do(t.Context(), d, "", emit) }))
				want := domain.ItemUnverified // o roteiro acabou no meio
				switch {
				case asked == 0:
					want = domain.ItemAction
				case asked >= v.asks:
					want = domain.ItemOK
				}
				if it.State != want || (len(id.calls) == 1) != (want == domain.ItemOK) || it.ID != string(v.command) {
					t.Errorf("%d respostas: %+v, chamadas %q", asked, it, id.calls)
				}
				if asked == 0 && !strings.Contains(it.Hint, "--passphrase-file") {
					t.Errorf("dica = %q", it.Hint)
				}
			}
		})
	}
}

// O arquivo de senha tem de ser comum, 0600 e sem link.
func TestIdentityPassphraseFile(t *testing.T) {
	for name, c := range map[string]struct {
		mode  fs.FileMode
		size  int
		link  bool
		state domain.ItemState
	}{
		"certo":  {0o600, 8, false, domain.ItemOK},
		"0644":   {0o644, 8, false, domain.ItemFail},
		"0400":   {0o400, 8, false, domain.ItemFail},
		"link":   {0o600, 8, true, domain.ItemFail},
		"grande": {0o600, 1 << 20, false, domain.ItemFail},
		"falta":  {0, 0, false, domain.ItemUnverified},
	} {
		for _, v := range verbs() {
			t.Run(name+"/"+v.name, func(t *testing.T) {
				id := &who{}
				w, d := identityDeps(t, id)
				path := passFile
				if c.mode != 0 {
					if err := w.disk.WriteFile(passFile, []byte(strings.Repeat("x", c.size)), c.mode); err != nil {
						t.Fatal(err)
					}
				}
				if c.link {
					w.disk.Symlink(passFile, "/p/atalho")
					path = "/p/atalho"
				}
				it := shown(t, items(func(emit func(domain.Event)) { v.do(t.Context(), d, path, emit) }))
				if it.State != c.state || (len(id.calls) == 1) != (c.state == domain.ItemOK) {
					t.Errorf("%+v, chamadas %q", it, id.calls)
				}
			})
		}
	}
}

// Já existe identidade: o new recusa antes de pedir a senha.
func TestIdentityExiste(t *testing.T) {
	id := &who{exists: true}
	_, d := identityDeps(t, id, typed, typed)
	it := shown(t, items(func(emit func(domain.Event)) { app.IdentityNew(t.Context(), d, "/p/copia", "", emit) }))
	if it.State != domain.ItemFail || len(id.calls) != 0 {
		t.Errorf("%+v, %q", it, id.calls)
	}
}

// O new e o show dão a chave inteira; o import, a impressão curta. O JSON leva a
// chave inteira nos três.
func TestIdentitySaida(t *testing.T) {
	id := &who{}
	_, d := identityDeps(t, id, typed, typed, typed)
	made := shown(t, items(func(emit func(domain.Event)) { app.IdentityNew(t.Context(), d, "/p/copia", "", emit) }))
	read := shown(t, items(func(emit func(domain.Event)) { app.IdentityImport(t.Context(), d, "/p/copia", "", emit) }))
	id.exists = true
	seen := shown(t, items(func(emit func(domain.Event)) { app.IdentityShow(t.Context(), d, emit) }))
	for _, it := range []domain.Item{made, read, seen} {
		if it.State != domain.ItemOK || it.Data["public"] != publicID {
			t.Errorf("%+v", it)
		}
	}
	// printf %s <publicID> | sha256sum, os 32 primeiros dígitos em grupos de 4.
	const print = "impressão ccea-e8c0-55b1-638b-930a-6991-2d3b-6e9b"
	if made.Detail != publicID || seen.Detail != publicID || read.Detail != print {
		t.Errorf("detalhes: %q, %q, %q", made.Detail, read.Detail, seen.Detail)
	}
}

// A recusa do provider é fail; o que não se conseguiu ver, unverified; sem
// identidade, o show é action.
func TestIdentityFalha(t *testing.T) {
	for _, c := range []struct {
		err   error
		state domain.ItemState
	}{
		{errors.New("as duas senhas são diferentes"), domain.ItemFail},
		{&fs.PathError{Op: "open", Path: "/p/copia", Err: fs.ErrPermission}, domain.ItemUnverified},
		{fmt.Errorf("parou: %w", context.Canceled), domain.ItemUnverified},
	} {
		for _, v := range verbs() {
			_, d := identityDeps(t, &who{err: c.err}, typed, typed)
			it := shown(t, items(func(emit func(domain.Event)) { v.do(t.Context(), d, "", emit) }))
			if it.State != c.state || it.Detail != c.err.Error() {
				t.Errorf("%s: %+v, quer %s", v.name, it, c.state)
			}
		}
	}
	_, d := identityDeps(t, &who{})
	it := shown(t, items(func(emit func(domain.Event)) { app.IdentityShow(t.Context(), d, emit) }))
	if it.State != domain.ItemAction || !strings.Contains(it.Hint, "devstack identity") {
		t.Errorf("%+v", it)
	}
}

// Gravar a identidade passa pela trava global.
func TestIdentityTrava(t *testing.T) {
	for _, v := range verbs() {
		id := &who{}
		w, d := identityDeps(t, id, typed, typed)
		lease, err := w.lock.TryAcquire(t.Context(), domain.CommandInstall)
		if err != nil {
			t.Fatal(err)
		}
		it := shown(t, items(func(emit func(domain.Event)) { v.do(t.Context(), d, "", emit) }))
		if it.State != domain.ItemFail || len(id.calls) != 0 {
			t.Errorf("%s: %+v, %q", v.name, it, id.calls)
		}
		if err := lease.Release(); err != nil {
			t.Fatal(err)
		}
	}
}

// A trava é solta no fim: o comando seguinte, no mesmo processo, roda.
func TestIdentitySoltaATrava(t *testing.T) {
	for _, v := range verbs() {
		id := &who{}
		w, d := identityDeps(t, id, typed, typed, typed, typed)
		for range 2 {
			if it := shown(t, items(func(emit func(domain.Event)) { v.do(t.Context(), d, "", emit) })); it.State != domain.ItemOK {
				t.Errorf("%s: %+v", v.name, it)
			}
		}
		lease, err := w.lock.TryAcquire(t.Context(), domain.CommandInstall)
		if err != nil {
			t.Fatalf("%s deixou a trava presa: %v", v.name, err)
		}
		if err := lease.Release(); err != nil {
			t.Fatal(err)
		}
	}
}

// O arquivo de senha vazio diz qual é e o que fazer.
func TestIdentityPassphraseVazia(t *testing.T) {
	for _, text := range []string{"", "\n", "\r\n"} {
		for _, v := range verbs() {
			id := &who{}
			w, d := identityDeps(t, id)
			if err := w.disk.WriteFile(passFile, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			it := shown(t, items(func(emit func(domain.Event)) { v.do(t.Context(), d, passFile, emit) }))
			if it.State != domain.ItemFail || !strings.Contains(it.Detail, passFile) ||
				!strings.Contains(it.Detail, "escreva a senha") || len(id.calls) != 0 {
				t.Errorf("%q %s: %+v", text, v.name, it)
			}
		}
	}
}

// Com o identity.txt estragado, o new mostra o erro do show sem pedir senha.
func TestIdentityNewEstragada(t *testing.T) {
	id := &who{exists: true, err: errors.New("identity.txt está estragado")}
	_, d := identityDeps(t, id, typed, typed)
	it := shown(t, items(func(emit func(domain.Event)) { app.IdentityNew(t.Context(), d, "/p/copia", "", emit) }))
	if it.State != domain.ItemFail || it.Detail != id.err.Error() || len(id.calls) != 0 {
		t.Errorf("%+v, %q", it, id.calls)
	}
}
