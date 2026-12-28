package testkit

import (
	"maps"
	"reflect"
	"slices"
	"strings"
)

// items é o que há no host, uma entrada por coisa: "hosts a.test", "pacote
// acl", "arquivo /x". O nome da entrada é o que a falha mostra.
type items map[string]any

func (s worldState) items() items {
	out := items{}
	addItems(out, "arquivo ", s.files)
	addItems(out, "hosts ", s.platform.hosts)
	addItems(out, "pacote ", s.platform.packages)
	addItems(out, "serviço ", s.platform.running)
	addItems(out, "site ", s.platform.sites)
	addItems(out, "travessia ", s.platform.open)
	if s.platform.ca != nil {
		out["ca"] = s.platform.ca
	}
	return out
}

func addItems[V any](out items, label string, m map[string]V) {
	for k, v := range m {
		out[label+k] = v
	}
}

// since devolve o que é novo ou diferente em relação a before.
func (i items) since(before items) items {
	out := maps.Clone(i)
	maps.DeleteFunc(out, func(k string, v any) bool { return reflect.DeepEqual(before[k], v) })
	return out
}

// lost devolve, em ordem, as entradas que now não tem ou tem diferentes.
func (i items) lost(now items) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(i)) {
		if !sameItem(k, i[k], now[k]) {
			out = append(out, k)
		}
	}
	return out
}

// sameItem compara a entrada inteira, menos no .bashrc e no .zshrc da pasta
// pessoal, em que o provider pode pôr um bloco (ADR 0028, item 3): ali basta que
// as linhas de antes continuem.
func sameItem(name string, old, now any) bool {
	a, okA := old.(file)
	b, okB := now.(file)
	if (name == "arquivo "+worldRC || name == "arquivo "+worldZshRC) && okA && okB {
		return keepsLines(string(a.data), string(b.data))
	}
	return reflect.DeepEqual(old, now)
}

// keepsLines diz se as linhas de old estão em now, inteiras e na mesma ordem.
func keepsLines(old, now string) bool {
	rest := strings.Split(now, "\n")
	for _, line := range strings.Split(strings.TrimSuffix(old, "\n"), "\n") {
		i := slices.Index(rest, line)
		if i < 0 {
			return false
		}
		rest = rest[i+1:]
	}
	return true
}
