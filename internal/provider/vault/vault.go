// Package vault é o provider do tipo vault-item: os destinos do cofre, um .env,
// um arquivo, vários, ou uma chave de um JSON (ADR 0001; ADR 0031). Nenhum erro
// nem nota daqui mostra valor: só caminho, nome de chave e número de linha.
package vault

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

const (
	kindEnv  = "env-file"
	kindFile = "file"
	kindGlob = "glob"
	kindJSON = "json"

	ignoreLimit = 10 * time.Second
)

// ignoreArgs desliga o core.fsmonitor, que é um comando do config do projeto.
func ignoreArgs() []string {
	return []string{"-c", "core.fsmonitor=false", "check-ignore", "-q", "--"}
}

// Describe declara o único comando que olha. Não remove: os destinos são do
// usuário (ADR 0036).
func Describe() provider.Descriptor {
	return provider.Descriptor{Kind: domain.KindVaultItem, Removal: domain.RemovalNever, Observations: []domain.Observation{
		{Program: "git", Prefix: ignoreArgs(), Limit: ignoreLimit},
	}}
}

// runner é o Observe da porta de leitura ou o Run da completa.
type runner func(ctx context.Context, c host.Call) (host.Result, error)

// reader é o que o Observe e o Apply usam para olhar.
type reader struct {
	fs         host.ReadFS
	run        runner
	data, home string
}

type observer struct{ reader }

// NewObserver observa pelas portas de leitura.
func NewObserver(ro host.ReadPorts) provider.Observer {
	return observer{reader{ro.FS, ro.Exec.Observe, path.Clean(ro.Data), path.Clean(ro.Home)}}
}

type applier struct {
	reader
	rw host.FS
}

// NewApplier aplica pelas portas completas.
func NewApplier(rw host.Ports) provider.Applier {
	return applier{reader{rw.FS, rw.Exec.Run, path.Clean(rw.Data), path.Clean(rw.Home)}, rw.FS}
}

// ask é o pedido lido.
type ask struct {
	ref         domain.Ref
	kind        string
	base, rel   string // a pasta do projeto, ou a pessoal, e o caminho dentro dela
	home        bool   // o destino está na pasta pessoal, fora do projeto
	item, key   string
	repo, scope string
	except      []string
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
	return a, nil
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
