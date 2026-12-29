// Package vault é o provider do tipo vault-item: os destinos do cofre, um .env,
// um arquivo, vários, ou uma chave de um JSON (ADR 0001; ADR 0031). Nenhum erro
// nem nota daqui mostra valor: só caminho, nome de chave e número de linha.
package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

const (
	kindEnv  = "env-file"
	kindFile = "file"
	kindGlob = "glob"
	kindJSON = "json"
)

// Describe declara o único comando que olha. Não remove: os destinos são do
// usuário (ADR 0036).
func Describe() provider.Descriptor {
	return provider.Descriptor{Kind: domain.KindVaultItem, Removal: domain.RemovalNever, Observations: []domain.Observation{
		{Program: "git", Prefix: vaultdisk.IgnoreArgs(), Limit: vaultdisk.IgnoreLimit},
	}}
}

// reader é o que o Observe e o Apply usam para olhar.
type reader struct {
	fs         host.ReadFS
	run        vaultdisk.Runner
	data, home string
}

type observer struct{ reader }

// NewObserver observa pelas portas de leitura.
func NewObserver(ro host.ReadPorts) provider.Observer {
	return observer{reader{ro.FS, ro.Exec.Observe, path.Clean(ro.Data), path.Clean(ro.Home)}}
}

type applier struct {
	reader
	rw    host.FS
	clock host.Clock // só o --force usa: é o nome da cópia
}

// NewApplier aplica pelas portas completas.
func NewApplier(rw host.Ports) provider.Applier { return newApplier(rw) }

func newApplier(rw host.Ports) applier {
	return applier{reader{rw.FS, rw.Exec.Run, path.Clean(rw.Data), path.Clean(rw.Home)}, rw.FS, rw.Clock}
}

// ask é o pedido lido.
type ask struct {
	ref         domain.Ref
	kind        string
	base, rel   string // a pasta do projeto, ou a pessoal, e o caminho dentro dela
	home        bool   // o destino está na pasta pessoal, fora do projeto
	item, key   string
	repo, scope string
	from        string // o cofre de onde o item vem, para o registro
	except      []string
	force       bool // troca também o que a pessoa editou, com cópia
}

// parse confere o pedido de novo: o config já o fez, mas é aqui que se grava.
func (r reader) parse(res domain.Resource) (ask, error) {
	spec := res.Spec
	a := ask{
		ref: res.Ref(), kind: spec["kind"], base: spec["dir"], key: spec["key"],
		repo: spec["repo"], scope: spec["scope"], except: strings.Fields(spec["except"]),
		item: res.ID[strings.LastIndex(res.ID, "/")+1:],
	}
	a.rel, a.home = strings.CutPrefix(spec["path"], "~/")
	if a.home {
		a.base, a.item = r.home, spec["item"]
	}
	folder, last := path.Split(a.rel)
	why := ""
	switch {
	case !slices.Contains([]string{kindEnv, kindFile, kindGlob, kindJSON}, a.kind):
		why = "kind desconhecido"
	case a.home && a.kind != kindJSON:
		why = "só json grava na pasta pessoal"
	case (a.kind == kindJSON) != (a.key != ""):
		why = "key é do json, e só dele"
	case !path.IsAbs(a.base) || a.item == "" || a.repo == "" || a.scope == "" || strings.Contains(a.scope, "/"):
		why = "falta a pasta, o item, o repositório ou o escopo"
	case !fs.ValidPath(a.rel) || a.rel == "." || strings.Contains(a.rel, `\`):
		why = "o caminho não é relativo e limpo"
	case slices.ContainsFunc(strings.Split(a.rel, "/"), a.reserved) || under(path.Join(a.base, a.rel), r.data):
		why = "o caminho passa por uma pasta do git ou do devstack"
	case strings.Contains(folder, "*") || (a.kind == kindGlob) != strings.Contains(last, "*"):
		why = "o * só vale no último segmento de um glob"
	}
	if why != "" {
		return ask{}, fmt.Errorf("%s: pedido inválido: %s", a.ref, why)
	}
	// A pasta do clone é uma só para dono/nome e a URL.
	clone, err := vaultgit.Dir(r.data, a.repo)
	a.from = path.Base(clone) + "#" + a.scope
	return a, err
}

// reserved: o que está ali executa comando ou é do próprio devstack.
// escolha do executor: na pasta pessoal, toda pasta devstack é recusada, porque
// o estado e o perfil ficam em pastas com esse nome que o provider não conhece.
func (a ask) reserved(part string) bool {
	return strings.EqualFold(part, ".git") || strings.EqualFold(part, ".devstack") ||
		a.home && strings.EqualFold(part, "devstack")
}

// under não diferencia a caixa: há disco que não diferencia.
func under(name, dir string) bool { return strings.HasPrefix(fold(name)+"/", fold(dir)+"/") }

// fold junta os nomes que um disco sem caixa junta, como no config.
func fold(s string) string { return strings.ToLower(strings.ToUpper(s)) }

// matches diz se name é um arquivo que o glob pede. O * não casa nome oculto,
// como no shell: um item hostil traria um .envrc.
func (a ask) matches(name string) bool {
	_, pattern := path.Split(a.rel)
	ok, err := path.Match(pattern, name)
	hidden := strings.HasPrefix(name, ".") && !strings.HasPrefix(pattern, ".")
	return ok && err == nil && !hidden && !a.reserved(name)
}

// id é o nome do destino no applied.json. A key de um json vem depois de uma
// quebra de linha, que nenhum path tem.
func (a ask) id(rel string) string {
	if a.kind == kindJSON {
		return path.Join(a.base, rel) + "\n" + a.key
	}
	return path.Join(a.base, rel)
}

func (r reader) source(a ask) (vaultgit.Source, error) {
	return vaultgit.Read(r.fs, r.data, a.repo, a.scope)
}

const errNoItem vaultdisk.Refusal = "o cofre não tem o item"

// open abre o cofre e devolve os arquivos do item, que têm de ser os que o
// devstack.toml declara: o age não diz quem cifrou.
func (r reader) open(a ask, s vaultgit.Source) ([]seal.File, error) {
	items, err := r.unlock(a.scope, s, domain.Secret{})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.ID == a.item {
			return it.Files, a.declared(it)
		}
	}
	return nil, fmt.Errorf("%w: %q no escopo %q", errNoItem, a.item, a.scope)
}

// unlock são todos os itens do escopo. Sem secret, abre com a identidade desta máquina.
func (r reader) unlock(scope string, s vaultgit.Source, secret domain.Secret) ([]seal.Item, error) {
	if s.Why != "" {
		return nil, errors.New(s.Why)
	}
	if len(secret.Reveal()) == 0 {
		name := path.Join(r.data, "identity.txt")
		id, err := r.fs.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: falta a identidade do cofre nesta máquina: rode devstack identity import", domain.ErrNeedsUser)
		}
		if err != nil {
			return nil, err
		}
		secret = domain.NewSecret(id)
		if _, err := seal.PublicKey(secret); err != nil {
			return nil, fmt.Errorf("%q está estragado: %w; %s", name, err, restore)
		}
	}
	items, err := seal.Decrypt(s.Sealed, scope, secret)
	if err != nil {
		return nil, fmt.Errorf("%w; se o arquivo %s.age está estragado, mova a pasta %q para outro lugar e repita: ela é clonada de novo", err, scope, s.Dir)
	}
	return items, nil
}

func (a ask) declared(it seal.Item) error {
	if it.Kind != a.kind {
		return fmt.Errorf("o item %q é %s no cofre e %s no devstack.toml", a.item, it.Kind, a.kind)
	}
	if len(it.Files) == 0 {
		return fmt.Errorf("o item %q não tem arquivo nenhum no cofre", a.item)
	}
	seen := map[string]bool{}
	for _, f := range it.Files {
		ok := f.Path == a.path()
		if a.kind == kindGlob {
			folder, name := path.Split(f.Path)
			want, _ := path.Split(a.rel)
			ok = folder == want && a.matches(name)
		}
		if !ok {
			return fmt.Errorf("o item %q traz %q, que não é o %q do devstack.toml", a.item, f.Path, a.path())
		}
		if seen[fold(f.Path)] {
			return fmt.Errorf("o item %q traz %q em duas caixas", a.item, f.Path)
		}
		seen[fold(f.Path)] = true
	}
	return nil
}

// path é o destino como está no devstack.toml.
func (a ask) path() string {
	if a.home {
		return "~/" + a.rel
	}
	return a.rel
}
