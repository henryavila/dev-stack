package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// Caminhos de que os lints dependem (ADR 0024, item 4): constantes, não
// flags. Mudar um deles muda o gatelint e passa pela governança.
const (
	modulePath = "github.com/henryavila/dev-stack"
	domainDir  = "internal/domain"
	secretName = "Secret"
	revealName = "Reveal"
	selfDir    = "gatelint"
)

// config diz aos lints onde ficam os tipos do produto. O main usa
// defaultConfig; os testes montam uma com o módulo de mentira deles.
type config struct {
	module     string   // caminho do módulo
	secretPkg  string   // pacote que declara o Secret
	secretType string   // nome do tipo
	reveal     string   // nome do método que entrega o valor
	vocabPkg   string   // pacote do vocabulário (D05-100)
	revealDirs []string // pacotes, relativos ao módulo, onde Reveal é permitido (D05-98)
}

func defaultConfig() config {
	// Quem lê segredo (D05-98): o formato do cofre e o provider (ADR 0031).
	return newConfig(modulePath, []string{"internal/seal", "internal/provider/vault"})
}

func newConfig(module string, revealDirs []string) config {
	return config{
		module:     module,
		secretPkg:  module + "/" + domainDir,
		secretType: secretName,
		reveal:     revealName,
		vocabPkg:   module + "/" + domainDir,
		revealDirs: revealDirs,
	}
}

// rel é o pacote relativo à raiz do módulo, sem o sufixo _test do pacote de
// teste externo; ok é falso fora do módulo.
func (c config) rel(pkg *types.Package) (string, bool) {
	p := strings.TrimSuffix(pkg.Path(), "_test")
	if p == c.module {
		return "", true
	}
	r, ok := strings.CutPrefix(p, c.module+"/")
	return r, ok
}

// relDir é o rel de quem está sendo analisado; fora do módulo, "".
func (c config) relDir(pass *analysis.Pass) string {
	r, ok := c.rel(pass.Pkg)
	if !ok {
		return ""
	}
	return r
}

// underAny: rel é uma das pastas dirs ou está abaixo dela.
func underAny(rel string, dirs ...string) bool {
	for _, d := range dirs {
		if rel == d || strings.HasPrefix(rel, d+"/") {
			return true
		}
	}
	return false
}

// isTestPos: a posição está num arquivo _test.go.
func isTestPos(pass *analysis.Pass, pos token.Pos) bool {
	f := pass.Fset.File(pos)
	return f != nil && strings.HasSuffix(f.Name(), "_test.go")
}

// sources são os arquivos do pacote escritos à mão. Com o cgo ligado, o
// go/packages entrega também os .go que o cgo gera no cache de build, cujo
// nome não termina em .go; eles ficam fora, e o L-CGO acusa o pacote pelo
// runtime/cgo.
func sources(pass *analysis.Pass) []*ast.File {
	var out []*ast.File
	for _, f := range pass.Files {
		if isSource(pass, f.Package) {
			out = append(out, f)
		}
	}
	return out
}

func isSource(pass *analysis.Pass, pos token.Pos) bool {
	f := pass.Fset.File(pos)
	return f != nil && strings.HasSuffix(f.Name(), ".go")
}

// funcKey identifica uma função ("pacote.Nome") ou um método
// ("pacote.Tipo.Nome"); "" para o que não tem pacote.
func funcKey(fn *types.Func) string {
	switch n := recvNamed(fn); {
	case fn.Pkg() == nil:
		return ""
	case !isMethod(fn):
		return fn.Pkg().Path() + "." + fn.Name()
	case n == nil:
		return ""
	default:
		return n.Obj().Pkg().Path() + "." + n.Obj().Name() + "." + fn.Name()
	}
}

// isMethod: fn é método (tem receptor).
func isMethod(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() != nil
}

// recvNamed é o tipo nomeado do receptor de um método (ou do ponteiro para
// ele), ou nil.
func recvNamed(fn *types.Func) *types.Named {
	if !isMethod(fn) {
		return nil
	}
	t := types.Unalias(fn.Type().(*types.Signature).Recv().Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	n, _ := t.(*types.Named)
	return n
}

// funcUses chama f para cada uso (chamada, valor ou expressão de método) de
// uma função ou método no pacote.
func funcUses(pass *analysis.Pass, f func(id *ast.Ident, fn *types.Func)) {
	for id, obj := range pass.TypesInfo.Uses {
		if fn, ok := obj.(*types.Func); ok && isSource(pass, id.Pos()) {
			f(id, fn)
		}
	}
}

// keyUses informa cada uso de uma função da tabela keys (funcKey → id).
func keyUses(pass *analysis.Pass, keys map[string]bool, f func(id *ast.Ident, key string)) {
	funcUses(pass, func(id *ast.Ident, fn *types.Func) {
		if k := funcKey(fn); keys[k] {
			f(id, k)
		}
	})
}

// callee é a função ou o embutido chamado, ou nil.
func callee(pass *analysis.Pass, call *ast.CallExpr) types.Object {
	return typeutil.Callee(pass.TypesInfo, call)
}

// constString é o valor de uma expressão constante de texto.
func constString(pass *analysis.Pass, e ast.Expr) (string, bool) {
	tv, ok := pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// named é o identificador que e cita, em x ou p.X; nil nas outras formas.
func named(e ast.Expr) *ast.Ident {
	switch x := e.(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return x.Sel
	}
	return nil
}

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, i := range items {
		m[i] = true
	}
	return m
}

func report(pass *analysis.Pass, pos token.Pos, id, format string, args ...any) {
	pass.Reportf(pos, "["+id+"] "+format, args...)
}
