package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

const aVault = minimal + "[vault]\nrepo = \"d/n\"\n"

// vaultItemWith é um cofre com um item env-file, com a chave key trocada pelo
// valor TOML value.
func vaultItemWith(key, value string) string {
	keys := map[string]string{"kind": `"env-file"`, "path": `".env"`}
	keys[key] = value
	text := aVault + "[vault.items.i]\n"
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		text += k + " = " + keys[k] + "\n"
	}
	return text
}

func vaultRepo(v string) string { return minimal + "[vault]\nrepo = " + v + "\n" }

// vaultAccepted são os arquivos com cofre que o schema e o Load aceitam.
func vaultAccepted() map[string]string {
	return map[string]string{
		"cofre sem item":    aVault,
		"cofre inteiro":     vaultItemWith("except", `["MAIL_HOST"]`) + "[vault.items.c]\nkind = \"json\"\npath = \"~/a.json\"\nkey = \"k\"\n",
		"cofre https":       vaultRepo(`"https://git.test:8443/a/b.git"`),
		"cofre file":        vaultRepo(`"file:///srv/cofre.git"`),
		"cofre no perfil":   minimal + "[profiles.prod]\n[profiles.prod.vault]\nrepo = \"d/n\"\n",
		"cofre que herda":   aVault + "[profiles.dev.vault]\nscope = \"x\"\n",
		"cofre desligado":   aVault + "[profiles.dev]\ndisable = [\"vault\"]\n",
		"item que completa": vaultItemWith("path", `"a"`) + "[profiles.dev.vault.items.i]\npath = \"b\"\n",
	}
}

// vaultRefused são os que os dois recusam.
func vaultRefused() map[string]string {
	out := map[string]string{
		"cofre sem repo":         minimal + "[vault]\n",
		"cofre com chave a mais": aVault + "x = 1\n",
		"item sem kind":          aVault + "[vault.items.i]\npath = \"a\"\n",
		"item sem path":          aVault + "[vault.items.i]\nkind = \"file\"\n",
		"item com chave a mais":  vaultItemWith("x", `"1"`),
		"kind do M5":             vaultItemWith("kind", `"login"`),
		"path vazio":             vaultItemWith("path", `""`),
		"scope vazio":            aVault + "scope = \"\"\n",
		"scope com barra":        aVault + "scope = \"a/b\"\n",
		"except ruim":            vaultItemWith("except", `["A-B"]`),
		"prod sem repo":          aVault + "[profiles.prod.vault]\n",
		"key vazia":              aVault + "[vault.items.i]\nkind = \"json\"\npath = \"a\"\nkey = \"\"\n",
	}
	for _, repo := range []string{"", "-u/x", "ext::x", "http://a.test/b", "https://u@a.test/b", "a/..", "file://a/b"} {
		out["repo "+repo] = vaultRepo(fmt.Sprintf("%q", repo))
	}
	return out
}

// vaultCrossed são os que só o Load recusa, e a descrição que o diz.
func vaultCrossed() []crossed {
	return []crossed{
		{"repo .git", vaultRepo(`"d/n.git"`), "vault.repo", "sem .git"},
		{"path que sai", vaultItemWith("path", `"../x"`), "vault.items.*.path", "sai do projeto"},
		{"json sem key", vaultItemWith("kind", `"json"`), "vault.items.*.key", "obrigatória em json"},
		{"except fora do env-file", vaultItemWith("kind", `"file"`) + "except = []\n", "vault.items.*.except", "só em env-file"},
		{"nome de item", aVault + "[vault.items.\"a/b\"]\nkind = \"file\"\npath = \"a\"\n", "vault.items", "128 bytes"},
		{"dois donos", vaultItemWith("path", `"a"`) + "[vault.items.j]\nkind = \"file\"\npath = \"a\"\n", "vault.items", "um item só"},
	}
}

// enums acha cada enum do schema, pelo caminho.
func enums(s any, at string, out map[string][]any) {
	m, ok := s.(keywords)
	if !ok {
		return
	}
	if list, ok := m["enum"].([]any); ok {
		out[at] = list
	}
	for k, v := range m {
		switch k {
		case "properties":
			for name, p := range v.(keywords) {
				enums(p, at+"."+name, out)
			}
		case "items":
			enums(v, at+"[]", out)
		case "additionalProperties":
			enums(v, at+".*", out)
		}
	}
}

// TestSchemaEnums: cada valor de enum passa pelos dois, e um de fora é
// recusado pelos dois. Enum novo sem arquivo aqui é erro.
func TestSchemaEnums(t *testing.T) {
	schema := published(t)
	files := map[string]func(string) string{
		"services.redis.start": func(v string) string { return minimal + "[services.redis]\nmin = \"7\"\nstart = " + v },
		"sites.*.template":     func(v string) string { return siteWith("template", v) },
		"sites.*.https":        func(v string) string { return aSite + "https = " + v },
		"vault.items.*.kind": func(v string) string {
			key := map[bool]string{true: "key = \"k\"\n"}[v == `"json"`]
			glob := map[bool]string{true: "*"}[v == `"glob"`]
			return aVault + "[vault.items.i]\npath = \"x" + glob + "\"\n" + key + "kind = " + v
		},
		"profiles.*.disable[]": func(v string) string { return minimal + "[profiles.dev]\ndisable = [" + v + "]" },
	}
	found := map[string][]any{}
	enums(schema, "", found)
	seen := map[string]bool{}
	for at, list := range found {
		key := strings.Replace(strings.TrimPrefix(at, "."), "profiles.prod.", "", 1)
		key = strings.TrimPrefix(key, "profiles.*.")
		if strings.HasSuffix(key, "disable[]") {
			key = "profiles.*.disable[]"
		}
		file, ok := files[key]
		if !ok {
			t.Errorf("enum em %q sem arquivo de teste", at)
			continue
		}
		seen[key] = true
		for _, v := range list {
			if bySchema, byLoad := judge(t, schema, file(fmt.Sprintf("%q", v))); bySchema != nil || byLoad != nil {
				t.Errorf("%s = %v: schema = %v, Load = %v", key, v, bySchema, byLoad)
			}
		}
		if bySchema, byLoad := judge(t, schema, file(`"zzz"`)); bySchema == nil || byLoad == nil {
			t.Errorf("%s = zzz: schema = %v, Load = %v", key, bySchema, byLoad)
		}
	}
	if len(seen) != len(files) {
		t.Errorf("enums achados = %v, quero os %d", slices.Sorted(maps.Keys(seen)), len(files))
	}
}
