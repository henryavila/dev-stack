package config_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/config"
	"github.com/henryavila/dev-stack/internal/domain"
)

// vaultExample é o do ADR 0031, item 3, sem mudança.
const vaultExample = `schema = 1
[project]
id = "fixture-a"

[vault]
repo = "dono/nome"
scope = "fixture-a"            # padrão: project.id

[vault.items.env]
kind = "env-file"
path = ".env"
except = ["MAIL_HOST"]         # chaves que outro dono escreve

[vault.items.composer]
kind = "json"
path = "~/.config/composer/auth.json"
key = "http-basic"

[vault.items.kit]
kind = "glob"
path = "certs/*.pem"
`

// vaultHead tem 5 linhas: o item começa na 6 e a primeira chave dele na 7.
const vaultHead = head + "[vault]\nrepo = \"d/n\"\n"

func vaultItem(name, kind, path, rest string) string {
	return fmt.Sprintf("[vault.items.%s]\nkind = %q\npath = %q\n%s", name, kind, path, rest)
}

func badVault() []bad {
	return []bad{
		{"cofre sem repo", head + "[vault]\n", []problem{{4, "vault.repo", "falta a chave"}}},
		{"scope vazio", vaultHead + "scope = \"\"\n", []problem{{6, "vault.scope", "não vale"}}},
		{"item vazio", vaultHead + "[vault.items.a]\n", []problem{
			{6, "vault.items.a.kind", "falta a chave"}, {6, "vault.items.a.path", "falta a chave"},
		}},
		{"kind do M5", vaultHead + vaultItem("a", "env-token", "a", ""), []problem{
			{7, "vault.items.a.kind", `"env-token" ainda não suportado nesta versão`},
		}},
		{"kind login", vaultHead + vaultItem("a", "login", "a", ""), []problem{{7, "vault.items.a.kind", "ainda não suportado nesta versão"}}},
		{"kind machines", vaultHead + vaultItem("a", "machines", "a", ""), []problem{{7, "vault.items.a.kind", "ainda não suportado nesta versão"}}},
		{"kind desconhecido", vaultHead + vaultItem("a", "x", "a", ""), []problem{{7, "vault.items.a.kind", "só aceita env-file, file, glob, json"}}},
		{"except em file", vaultHead + vaultItem("a", "file", "a", "except = [\"A\"]\n"), []problem{{9, "vault.items.a.except", "só vale em env-file"}}},
		{"except vazio em json", vaultHead + vaultItem("a", "json", "a", "key = \"k\"\nexcept = []\n"), []problem{{10, "vault.items.a.except", "só vale em env-file"}}},
		{"except em glob", vaultHead + vaultItem("a", "glob", "*", "except = [\"A\"]\n"), []problem{{9, "vault.items.a.except", "só vale em env-file"}}},
		{"except ruim", vaultHead + vaultItem("a", "env-file", ".env", "except = [\n\"A\",\n\"A-B\",\n\"1A\",\n\"A\\n\"]\n"), []problem{
			{11, "vault.items.a.except", "o elemento 2 da lista não é um nome"}, {12, "vault.items.a.except", "o elemento 3"}, {13, "vault.items.a.except", "o elemento 4"},
		}},
		{"json sem key", vaultHead + vaultItem("a", "json", "a", ""), []problem{{6, "vault.items.a.key", "falta a chave"}}},
		{"key vazia", vaultHead + vaultItem("a", "json", "a", "key = \"\"\n"), []problem{{9, "vault.items.a.key", "não vale"}}},
		{"key em env-file", vaultHead + vaultItem("a", "env-file", "a", "key = \"k\"\n"), []problem{{9, "vault.items.a.key", "só vale em json"}}},
		{"key em file", vaultHead + vaultItem("a", "file", "a", "key = \"k\"\n"), []problem{{9, "vault.items.a.key", "só vale em json"}}},
		{"key em glob", vaultHead + vaultItem("a", "glob", "*", "key = \"k\"\n"), []problem{{9, "vault.items.a.key", "só vale em json"}}},
		{"todos os erros de uma vez", head + "[vault]\nrepo = \"x\"\nscope = \"a/b\"\n" + vaultItem("a", "file", "../a", "key = \"k\"\n"), []problem{
			{5, "vault.repo", "dono/nome"}, {6, "vault.scope", "não vale"}, {9, "vault.items.a.path", "sai da pasta"}, {10, "vault.items.a.key", "json"},
		}},
	}
}

func badVaultPaths() []bad {
	var out []bad
	for _, c := range []struct{ kind, path, text string }{
		{"file", "", "é uma pasta"}, {"file", "a\x00", "invisível"}, {"file", "a\nb", "invisível"}, {"file", "a\u202eb", "invisível"},
		{"file", "/etc/passwd", "relativo"}, {"file", "..", "sai da pasta"}, {"file", "../a", "sai da pasta"},
		{"glob", "a/../../*", "sai da pasta"}, {"json", "~/../a", "sai da pasta"}, {"json", "~//etc/a", "relativo"},
		{"file", ".", "é uma pasta"}, {"file", "a/..", "é uma pasta"}, {"file", "a/b/..", "é uma pasta"}, {"file", "a/.", "é uma pasta"}, {"json", "~/a/b/..", "é uma pasta"},
		{"file", "x/../ a", "espaço na ponta"}, {"file", "a /.", "é uma pasta"}, {"json", "~/ a", "espaço na ponta"}, {"file", "./a ", "espaço na ponta"},
		{"file", "a\u3164", "invisível"}, {"file", "a\ufe0f", "invisível"}, {"json", "~/a#b", "tem #"}, {"json", "a#b", "tem #"}, {"file", "certs/", "é uma pasta"}, {"json", "~/", "é uma pasta"},
		{"env-file", "~/.env", "só vale em json"}, {"file", "~/a", "só vale em json"}, {"glob", "~/*", "só vale em json"},
		{"file", "~", "fora do começo"}, {"json", "~ana/a", "fora do começo"}, {"json", "a/~/b", "fora do começo"},
		{"json", "~/a~", "fora do começo"}, {"json", "~/~/a", "fora do começo"}, {"file", `..\a`, "fora do começo"},
		{"file", ".git", "pasta .git"}, {"file", ".git/hooks/pre-commit", "pasta .git"}, {"file", "a/.GIT/config", "pasta .git"},
		{"file", "./x/../.git/config", "pasta .git"}, {"glob", ".git/hooks/*", "pasta .git"}, {"json", "~/a/.git/x", "pasta .git"},
		{"file", ".devstack/devstack.toml", "pasta .devstack"}, {"file", ".devstack/devstack.lock", "pasta .devstack"},
		{"glob", ".devstack/steps/*.sh", "pasta .devstack"}, {"file", "a/../.DevStack/x", "pasta .devstack"}, {"file", ".devstack", "pasta .devstack"},
		{"file", "a*", "só vale em glob"}, {"env-file", ".env*", "só vale em glob"}, {"json", "~/a*", "só vale em glob"},
		{"glob", "a*/b.pem", "último segmento"}, {"glob", "a*/*.pem", "último segmento"}, {"glob", "**/a", "último segmento"},
		{"glob", "certs/a.pem", "último segmento"}, {"glob", "certs/?*", "só aceita *"}, {"glob", "[ab]/*", "só aceita *"}, {"glob", "*]", "só aceita *"},
	} {
		rest := map[bool]string{true: "key = \"k\"\n"}[c.kind == "json"]
		out = append(out, bad{"path " + c.kind + " " + fmt.Sprintf("%q", c.path),
			vaultHead + fmt.Sprintf("[vault.items.a]\nkind = %q\n\npath = \"%s\"\n%s", c.kind, tomlEscaped(c.path), rest),
			[]problem{{9, "vault.items.a.path", c.text}}})
	}
	return out
}

func tomlEscaped(s string) string {
	return strings.NewReplacer("\x00", `\u0000`, "\n", `\n`, `\`, `\\`).Replace(s)
}

func TestLoadVaultExample(t *testing.T) {
	p := mustLoad(t, vaultExample)
	if want := (config.VaultConfig{Repo: "https://github.com/dono/nome.git", Scope: "fixture-a"}); p.Vault != want {
		t.Errorf("Vault = %+v, quero %+v", p.Vault, want)
	}
	req := func(key, id string, spec map[string]string) domain.Requirement {
		spec["repo"], spec["scope"] = "https://github.com/dono/nome.git", "fixture-a"
		return domain.Requirement{By: "fixture-a", Key: key, Resource: domain.Resource{Kind: domain.KindVaultItem, ID: id, Spec: spec}}
	}
	want := []domain.Requirement{
		req("vault.items.composer", "~/.config/composer/auth.json#http-basic", map[string]string{
			"kind": "json", "path": "~/.config/composer/auth.json", "key": "http-basic", "item": "composer",
		}),
		req("vault.items.env", "fixture-a/env", map[string]string{
			"kind": "env-file", "path": ".env", "except": "MAIL_HOST", "dir": "/srv/a",
		}),
		req("vault.items.kit", "fixture-a/kit", map[string]string{
			"kind": "glob", "path": "certs/*.pem", "dir": "/srv/a",
		}),
	}
	if !reflect.DeepEqual(p.Requirements, want) {
		t.Errorf("pedidos = %+v\nquero %+v", p.Requirements, want)
	}
	if v := mustLoad(t, head).Vault; v != (config.VaultConfig{}) {
		t.Errorf("sem a seção, Vault = %+v", v)
	}
}

// TestLoadVaultSpec: o que o pedido leva quando o TOML diz pouco ou de outro
// jeito.
func TestLoadVaultSpec(t *testing.T) {
	for _, c := range []struct{ name, body, key, want string }{
		{"scope padrão", vaultItem("i", "file", "a", ""), "scope", "a"},
		{"path limpo", vaultItem("i", "file", "./x//y/../a", ""), "path", "x/a"},
		{"path limpo na pasta pessoal", vaultItem("i", "json", "~/./x/../a", "key = \"k\"\n"), "path", "~/a"},
		{"pasta oculta", vaultItem("i", "file", ".config/.gitignore", ""), "path", ".config/.gitignore"},
		{".devstack de dentro", vaultItem("i", "file", "a/.devstack/x", ""), "path", "a/.devstack/x"},
		{"colchete fora do glob", vaultItem("i", "file", "app/[id]/a?", ""), "path", "app/[id]/a?"},
		{".devstack na pasta pessoal", vaultItem("i", "json", "~/.devstack/x", "key = \"k\"\n"), "path", "~/.devstack/x"},
		{"cerquilha fora do json", vaultItem("i", "file", "a#b", ""), "path", "a#b"},
		{"json no projeto", vaultItem("i", "json", "a", "key = \"k\"\n"), "dir", "/srv/a"},
		{"key com ponto e barra", vaultItem("i", "json", "a", "key = \"a.b/c\"\n"), "key", "a.b/c"},
		{"except ordenado, sem repetir", vaultItem("i", "env-file", "a", "except = [\"B\", \"_a1\", \"B\"]\n"), "except", "B _a1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := mustLoad(t, vaultHead+c.body).Requirements[0].Resource.Spec[c.key]; got != c.want {
				t.Errorf("%s = %q, quero %q", c.key, got, c.want)
			}
		})
	}
	spec := mustLoad(t, vaultHead+vaultItem("i", "env-file", "a", "")).Requirements[0].Resource.Spec
	if v, ok := spec["except"]; !ok || v != "" {
		t.Errorf("sem except, spec = %v; quero a chave presente e vazia", spec)
	}
}

func TestLoadVaultRepo(t *testing.T) {
	repo := func(v string) string { return head + "[vault]\n\nrepo = '" + v + "'\n" }
	const github = "https://github.com/"
	item := vaultItem("i", "json", "~/a", "key = \"k\"\n")
	for v, want := range map[string]string{
		"dono/nome": github + "dono/nome.git", "Dono-1/.github": github + "Dono-1/.github.git",
		"d/a.b_c-d": github + "d/a.b_c-d.git", "d_x/n": github + "d_x/n.git",
		github + "dono/nome": github + "dono/nome.git", github + "dono/nome.git": github + "dono/nome.git",
		"https://GitHub.com/dono/nome":      github + "dono/nome.git",
		"https://Git.Test:8443/A/b/c":       "https://git.test:8443/A/b/c",
		"https://git.test:8443/a/b/c.git":   "https://git.test:8443/a/b/c.git",
		"https://github.com.test/dono/nome": "https://github.com.test/dono/nome",
		"file:///srv/Cofre.git":             "file:///srv/Cofre.git", "file:///a": "file:///a",
	} {
		p := mustLoad(t, repo(v)+item)
		if got := p.Requirements[0].Resource.Spec["repo"]; p.Vault.Repo != want || got != want {
			t.Errorf("repo %q: Vault = %q, pedido = %q; quero %q", v, p.Vault.Repo, got, want)
		}
	}
	for _, v := range []string{
		"", "nome", "-x/n", "--upload-pack=x", "-", "d/", "/n", "d/.", "d/..", "../n", "a/b/c", "d/n.git", "d.x/n", "d/n ", " d/n", "d/n;x",
		"ext::sh -c x", "ext::x", "ext::https://a.test/b", "http://a.test/b", "git://a.test/b", "HTTPS://a.test/b", "git@a.test:d/n", "/srv/a", "./a",
		"https://a.test", "https://a.test/", "https://-a.test/b", "https:///b", "https://a.test/b?x=1", "https://a.test/b#x", "https://a.test/../b",
		"https://a.test/%2e%2e/b", "https://a.test/b c", `https://a.test/b\c`, "https://sentinela@a.test/b", "https://u:sentinela@a.test/b",
		"https://a.test/b?token=sentinela", "file://a/b", "file://", "file:///", "file:a", "file:///a/../b", "file://../a",
	} {
		_, got := load(repo(v))
		if len(got) != 1 || got[0].Line != 6 || got[0].Key != "vault.repo" || !strings.Contains(got[0].Message, "dono/nome") {
			t.Errorf("repo = %q: problemas = %+v", v, got)
			continue
		}
		if strings.Contains(got[0].Message, "sentinela") {
			t.Errorf("a mensagem mostra o que pode ser senha: %q", got[0].Message)
		}
	}
	for _, v := range []string{`d/n\n`, `d/n\u0000`} {
		if _, got := load(head + "[vault]\nrepo = \"" + v + "\"\n"); len(got) != 1 || got[0].Line != 5 {
			t.Errorf("repo = %q: problemas = %+v", v, got)
		}
	}
}

// TestLoadVaultLikeSeal: escopo e nome de item são o segment do seal, e key é
// o label. O config não pode importá-lo: os casos são os do hostile_test.go de
// lá, mais as pontas do limite.
func TestLoadVaultLikeSeal(t *testing.T) {
	long := strings.Repeat("a", 128)
	for _, c := range []struct {
		value       string
		name, label bool
	}{
		{"a", true, true}, {"Fixture-A", true, true}, {"é b", true, true}, {`a\\b`, true, true}, {long, true, true},
		{"", false, false}, {long + "a", false, false}, {"a/b", false, true}, {" a", false, false}, {"a ", false, false},
		{`a\u001b[2J`, false, false}, {`a\nb`, false, false}, {`a\u202eb`, false, false}, {`a\u200bb`, false, false},
		{`a\u3164b`, false, false}, {`a\ufe0fb`, false, false}, {`a\U000e0100b`, false, false}, {`a\u034fb`, false, false},
	} {
		for at, text := range map[string]struct {
			body string
			want bool
		}{
			"scope": {"scope = \"" + c.value + "\"\n", c.name},
			"item":  {"[vault.items.\"" + c.value + "\"]\nkind = \"file\"\npath = \"a\"\n", c.name},
			"key":   {"[vault.items.i]\nkind = \"json\"\npath = \"a\"\nkey = \"" + c.value + "\"\n", c.label},
		} {
			_, got := load(vaultHead + text.body)
			if (len(got) == 0) != text.want || len(got) > 1 {
				t.Errorf("%s = %q: problemas = %+v, quero aceito = %v", at, c.value, got, text.want)
			}
			if len(got) == 1 && (!tame(got[0].Message) || got[0].Line < 6) {
				t.Errorf("%s = %q: problema = %+v", at, c.value, got[0])
			}
		}
	}
	// O limite é do caminho limpo, com o ~/, como no seal.
	for size, want := range map[int]int{1024: 0, 1025: 1} {
		for _, body := range []string{
			vaultItem("i", "file", strings.Repeat("a", size), ""),
			vaultItem("i", "file", "./x/../"+strings.Repeat("a", size), ""),
			vaultItem("i", "json", "~/"+strings.Repeat("a", size-2), "key = \"k\"\n"),
		} {
			if _, got := load(vaultHead + body); len(got) != want {
				t.Errorf("path de %d bytes: problemas = %.300v", size, got)
			}
		}
	}
}

// TestLoadVaultClash: dois itens no mesmo destino, ou um dentro do outro.
func TestLoadVaultClash(t *testing.T) {
	type dest struct{ kind, path, key string }
	for _, c := range []struct {
		name string
		a, b dest
		want bool
	}{
		{"mesmo file", dest{"file", "a", ""}, dest{"file", "a", ""}, true},
		{"mesmo, escrito de outro jeito", dest{"file", "x/../a", ""}, dest{"env-file", "./a", ""}, true},
		{"json e file", dest{"json", "a", "k"}, dest{"file", "a", ""}, true},
		{"json com a mesma chave", dest{"json", "~/a", "k"}, dest{"json", "~/a", "k"}, true},
		{"json com outra chave", dest{"json", "~/a", "k"}, dest{"json", "~/a", "j"}, false},
		{"projeto e pasta pessoal", dest{"json", "~/a", "k"}, dest{"json", "a", "k"}, false},
		{"um dentro do outro", dest{"file", "a", ""}, dest{"file", "a/b/c", ""}, true},
		{"json dentro de json", dest{"json", "~/a", "k"}, dest{"json", "~/a/b", "j"}, true},
		{"só o começo do nome", dest{"file", "a", ""}, dest{"file", "ab", ""}, false},
		{"outra caixa", dest{"env-file", ".env", ""}, dest{"file", ".ENV", ""}, true},
		{"outra caixa, com o K do kelvin", dest{"file", "k", ""}, dest{"file", "\u212a", ""}, true},
		{"outra caixa, com o s longo", dest{"file", "s", ""}, dest{"file", "\u017f", ""}, true},
		{"outra caixa, um dentro do outro", dest{"file", "A", ""}, dest{"file", "a/b", ""}, true},
		{"outra caixa no glob", dest{"glob", "C/*.PEM", ""}, dest{"file", "c/a.pem", ""}, true},
		{"outra caixa na key", dest{"json", "a", "k"}, dest{"json", "a", "K"}, false},
		{"glob que casa", dest{"glob", "c/*.pem", ""}, dest{"file", "c/a.pem", ""}, true},
		{"glob que não casa", dest{"glob", "c/*.pem", ""}, dest{"file", "c/a.key", ""}, false},
		{"glob em outra pasta", dest{"glob", "c/*.pem", ""}, dest{"file", "a.pem", ""}, false},
		{"glob na pasta que é arquivo", dest{"glob", "c/*", ""}, dest{"file", "c", ""}, true},
		{"globs que se cruzam", dest{"glob", "a*", ""}, dest{"glob", "*.pem", ""}, true},
		{"globs com outro fim", dest{"glob", "*.pem", ""}, dest{"glob", "*.key", ""}, false},
		{"globs com outro começo", dest{"glob", "a*", ""}, dest{"glob", "b*", ""}, false},
		{"globs com meio", dest{"glob", "ab*x*", ""}, dest{"glob", "a*y*z", ""}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, pair := range [][2]dest{{c.a, c.b}, {c.b, c.a}} {
				text := vaultHead
				for i, d := range pair {
					rest := map[bool]string{true: "key = \"" + d.key + "\"\n"}[d.key != ""]
					text += vaultItem(string(rune('p'+i)), d.kind, d.path, rest)
				}
				_, got := load(text)
				if (len(got) == 1) != c.want || len(got) > 1 {
					t.Fatalf("problemas = %+v, quero choque = %v", got, c.want)
				}
				if c.want && (got[0].Key != "vault.items.q.path" || got[0].Line == 0 || !strings.Contains(got[0].Message, `do item "p"`)) {
					t.Errorf("problema = %+v", got[0])
				}
			}
		})
	}
	// Muitos itens no mesmo destino: um problema por item, não um por par.
	var many strings.Builder
	for i := range 500 {
		many.WriteString(vaultItem(fmt.Sprintf("i%d", i), "file", "a", ""))
	}
	if _, got := load(vaultHead + many.String()); len(got) != 499 {
		t.Errorf("problemas = %d, quero 499", len(got))
	}
}

// TestLoadVaultProfile: o except se une, e o erro sai de onde está escrito.
func TestLoadVaultProfile(t *testing.T) {
	// O texto colado em except pode ser CHAVE=valor: a mensagem diz só onde.
	pasted := vaultHead + vaultItem("i", "env-file", ".env", "except = [\"A\"]\n") + "[profiles.dev.vault.items.i]\nexcept = [\"A\",\n\"A=sentinela\"]\n"
	if _, got := loadFiles(pasted, "dev", nil); len(got) != 1 || got[0].Line != 12 ||
		!strings.Contains(got[0].Message, "o elemento 2 ") || strings.Contains(got[0].Message, "sentinela") {
		t.Errorf("except colado: problemas = %+v", got)
	}
	base := vaultHead + vaultItem("i", "env-file", ".env", "except = [\"B\"]\n") + "[profiles.dev.vault.items.i]\n"
	p, problems := loadFiles(base+"except = [\"A\", \"B\"]\n", "dev", nil)
	if len(problems) != 0 || p.Requirements[0].Resource.Spec["except"] != "A B" || p.Requirements[0].Key != "profiles.dev.vault.items.i" {
		t.Errorf("pedidos = %+v, problemas = %+v", p.Requirements, problems)
	}
	_, problems = loadFiles(base+"path = \"../x\"\n", "dev", nil)
	if len(problems) != 1 || problems[0].Line != 11 || problems[0].Key != "profiles.dev.vault.items.i.path" {
		t.Errorf("problemas = %+v", problems)
	}
	partial := vaultHead + vaultItem("i", "json", "a", "key = \"k\"\n") + "[profiles.dev.vault.items.i]\npath = \"b\"\n"
	p, problems = loadFiles(partial, "dev", nil)
	if len(problems) != 0 || p.Requirements[0].Resource.Spec["path"] != "b" || p.Requirements[0].Resource.Spec["key"] != "k" {
		t.Errorf("item completado: pedidos = %+v, problemas = %+v", p.Requirements, problems)
	}
	off := vaultHead + vaultItem("i", "env-file", ".env", "") + "[profiles.dev]\ndisable = [\"vault\"]\n"
	p, problems = loadFiles(off, "dev", nil)
	if len(problems) != 0 || len(p.Requirements) != 0 || p.Vault != (config.VaultConfig{}) {
		t.Errorf("desligado: projeto = %+v, problemas = %+v", p, problems)
	}
}
