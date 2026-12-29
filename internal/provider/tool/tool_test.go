package tool

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

const (
	askVersion = "mise --version"
	list       = "mise ls --installed --json node"
	curl       = "curl -fsSL --retry 2 --proto =https --max-filesize 150000000 https://exemplo.test/mise.tar.gz"
	install22  = "mise install node@22"
)

func resultOf(stdout string) host.Result { return host.Result{Stdout: []byte(stdout)} }

func exec(v string) string { return "mise exec node@" + v + " -- node --version" }

func TestObserve(t *testing.T) {
	asked := map[string]string{"min": "22", "below": "23"}
	for name, c := range map[string]struct {
		have []string
		do   func(b *box)
		want map[string]string // nil é "não existe"
		ran  []string
	}{
		"nenhuma versão": {nil, nil, nil, []string{askVersion, list}},
		"uma":            {[]string{"22.4.1"}, nil, asked, []string{askVersion, list, exec("22.4.1")}},
		"três, a maior que cabe": {[]string{"22.9.0", "24.1.0", "22.10.0"}, nil, asked,
			[]string{askVersion, list, exec("22.10.0")}},
		"três, nenhuma cabe": {[]string{"18.1.0", "20.2.0", "19.9.9"}, nil, map[string]string{"version": "20.2.0"},
			[]string{askVersion, list}},
		"o que não é versão não conta": {[]string{"ref:main", "--help", "22", "22.1", "022.1.0", "lts-jod"}, nil, nil,
			[]string{askVersion, list}},
		"ainda não instalada": {nil, func(b *box) {
			b.answer["ls"] = resultOf(`[{"version":"22.1.0","installed":false}]`)
		}, nil, []string{askVersion, list}},
		"sem o mise": {nil, func(b *box) { b.ok(b.FS.Remove(data + "/bin/mise")) }, nil, nil},
		"outro mise": {[]string{"22.4.1"}, func(b *box) { b.answer["--version"] = resultOf("2025.1.0 linux-x64") },
			map[string]string{"mise": "versão 2025.1.0"}, []string{askVersion}},
		"mise de versão que é o começo da fixada": {[]string{"22.4.1"}, func(b *box) { b.answer["--version"] = resultOf("9.9.1 linux-x64") },
			map[string]string{"mise": "versão 9.9.1"}, []string{askVersion}},
		"mise sem permissão": {[]string{"22.4.1"}, func(b *box) { b.put(data+"/bin/mise", exe, 0o644) },
			map[string]string{"mise": "sem permissão de execução"}, nil},
		"sem o bloco": {[]string{"22.4.1"}, func(b *box) { b.put(bashrc, theirs, 0o644) },
			map[string]string{"shell": "sem o bloco do mise em " + bashrc}, []string{askVersion, list, exec("22.4.1")}},
		"sem o bloco no zshrc": {[]string{"22.4.1"}, func(b *box) { b.put(zshrc, "", 0o644) },
			map[string]string{"shell": "sem o bloco do mise em " + zshrc}, []string{askVersion, list, exec("22.4.1")}},
	} {
		b := newBox(t).withMise(c.have...)
		b.put(bashrc, ours(t), 0o644)
		if c.do != nil {
			c.do(b)
		}
		st, err := b.observe(node22())
		if err != nil || st.Exists != (c.want != nil) || !maps.Equal(st.Spec, c.want) {
			t.Errorf("%s: %+v %v, quer %v", name, st, err, c.want)
		}
		if got := b.ran(); !slices.Equal(got, c.ran) {
			t.Errorf("%s: rodou %q, quer %q", name, got, c.ran)
		}
	}
}

// Com a versão exata pedida, outra da mesma faixa não serve.
func TestVersaoExata(t *testing.T) {
	exact := node(attrVersion, "22.4.1")
	b := newBox(t).withMise("22.4.0", "22.9.0")
	b.put(bashrc, ours(t), 0o644)
	if st, err := b.observe(exact); err != nil || !maps.Equal(st.Spec, map[string]string{attrVersion: "22.9.0"}) {
		t.Errorf("com outra: %+v %v", st, err)
	}
	b.ran()
	b.have = append(b.have, "22.4.1")
	if st, err := b.observe(exact); err != nil || !maps.Equal(st.Spec, exact.Spec) {
		t.Errorf("com ela: %+v %v", st, err)
	}
	b.wantRan(askVersion, list, exec("22.4.1"))
}

// Sem o mise, ou com outro, o pedido que ele não instalaria é erro do Observe: o
// plano para ali, e nada é baixado.
func TestPedidoRecusadoSemMise(t *testing.T) {
	for _, other := range []bool{false, true} {
		b := newBox(t)
		if other {
			b.withMise()
			b.answer["--version"] = resultOf("2025.1.0 x")
		}
		st, err := b.observe(node(domain.SpecBelow, "23"))
		refused(t, err, "não tem piso")
		if st.Exists || st.Spec != nil {
			t.Errorf("com outro mise: %v; devolveu %+v", other, st)
		}
	}
}

// O disco que falha num passo é erro do provider, e nada segue depois dele.
func TestDiscoQueFalha(t *testing.T) {
	const dot, left = home + "/dot", "/.devstack-1"
	for _, c := range []struct {
		bad     string
		fresh   bool // sem o mise
		observe bool // o Observe também passa por ele
	}{
		{"listar " + home, false, true},
		{"ver " + bashrc, false, true},
		{"ler " + bashrc, false, true},
		{"ver " + data + "/bin/mise", false, true},
		{"listar " + data + "/bin", false, false},
		{"mudar " + data + "/bin" + left, false, false},
		{"mudar " + data + "/bin", true, false},
		{"mudar " + data + "/bin/mise", true, false},
		{"listar " + dot, false, false},
		{"mudar " + dot + left, false, false},
		{"mudar " + dot + "/rc", false, false},
	} {
		b := newBox(t)
		if !c.fresh {
			b.withMise("22.1.0")
			b.put(data+"/bin"+left, "", 0o600)
		}
		b.ok(b.FS.MkdirAll(dot, 0o755))
		b.put(dot+left, "", 0o600)
		b.put(dot+"/rc", theirs, 0o600)
		b.links[bashrc] = dot + "/rc"
		b.bad = c.bad
		if _, err := b.observe(node22()); errors.Is(err, errBoom) != c.observe {
			t.Errorf("%s: o Observe devolveu %v", c.bad, err)
		}
		if err := b.apply(node22()); !errors.Is(err, errBoom) || b.text(dot+"/rc") != theirs {
			t.Errorf("%s: o Apply devolveu %v; %q", c.bad, err, b.text(dot+"/rc"))
		}
		if n := len(b.writes); strings.HasPrefix(c.bad, "mudar ") && b.writes[n-1] != strings.TrimPrefix(c.bad, "mudar ") {
			t.Errorf("%s: seguiu até %q", c.bad, b.writes)
		}
	}
}

// O comando que falha no Apply para tudo, e o erro cita o fim do stderr.
func TestComandoQueFalhaNoApply(t *testing.T) {
	for _, key := range []string{"--version", "ls", "readlink"} {
		b := newBox(t).withMise("22.1.0")
		b.put(home+"/rc", theirs, 0o644)
		b.links[bashrc] = home + "/rc"
		b.answer[key] = host.Result{Code: 3, Stdout: []byte(home + "/rc"), Stderr: []byte(strings.Repeat("a", 500) + strings.Repeat("b", 399))}
		err := b.apply(node22())
		refused(t, err, key, `código 3: "a`+strings.Repeat("b", 399)+`"`)
		if b.writes != nil || b.text(home+"/rc") != theirs {
			t.Errorf("%s: mudou %q", key, b.writes)
		}
	}
}

// O que não se pôde conferir é erro, nunca "não existe".
func TestObserveErro(t *testing.T) {
	bad := host.Result{Code: 1, Stdout: []byte("[]"), Stderr: []byte("motivo")}
	for name, c := range map[string]struct {
		do   func(b *box)
		want []string
	}{
		"instalada e não roda": {func(b *box) { b.broken = true },
			[]string{"node 22.4.1 está instalado e não roda", "libatomic", data + "/mise/installs/node/22.4.1"}},
		"responde outra versão": {func(b *box) { b.answer["exec"] = resultOf("v20.0.0\n") }, []string{`respondeu "v20.0.0"`}},
		"exec não abre":         {func(b *box) { b.fail = "exec" }, []string{errBoom.Error()}},
		"ls falha":              {func(b *box) { b.answer["ls"] = bad }, []string{"código 1", "motivo"}},
		"ls não abre":           {func(b *box) { b.fail = "ls" }, []string{errBoom.Error()}},
		"ls ilegível":           {func(b *box) { b.answer["ls"] = resultOf("nada") }, []string{"não se lê"}},
		"mise falha":            {func(b *box) { b.answer["--version"] = bad }, []string{"motivo", "apague"}},
		"mise não abre":         {func(b *box) { b.fail = "--version" }, []string{errBoom.Error(), "apague"}},
		"mise é pasta": {func(b *box) {
			b.ok(b.FS.Remove(data + "/bin/mise"))
			b.ok(b.FS.MkdirAll(data+"/bin/mise", 0o755))
		}, []string{"não é um arquivo"}},
		"arquitetura": {func(b *box) {
			b.ok(b.FS.Remove(data + "/bin/mise"))
			b.rel = pinned("arm64")
		}, []string{"arquitetura não suportada"}},
	} {
		b := newBox(t).withMise("22.4.1")
		c.do(b)
		st, err := b.observe(node22())
		if st.Exists || st.Spec != nil {
			t.Errorf("%s: devolveu %+v com o erro", name, st)
		}
		t.Log(name, err)
		refused(t, err, c.want...)
	}
}

// O ambiente e a pasta de cada chamada ao mise: nenhuma lê a configuração da
// pessoa nem de um repositório, e só o install usa a rede e mexe no cache.
func TestAmbienteDoMise(t *testing.T) {
	b := newBox(t)
	b.ok(b.apply(node22()))
	_, err := b.observe(node22())
	b.ok(err)
	base := []string{
		"MISE_DATA_DIR=" + data + "/mise", "MISE_CACHE_DIR=" + data + "/mise/cache",
		"MISE_STATE_DIR=" + data + "/mise/state", "MISE_CONFIG_DIR=" + data + "/mise/config",
		"MISE_NODE_DEFAULT_PACKAGES_FILE=" + data + "/mise/sem-pacotes-padrao", "MISE_NO_CONFIG=1", "MISE_YES=1",
	}
	seen := map[string]bool{}
	for _, c := range b.calls {
		want, dir := base, data+"/bin"
		switch {
		case c.Argv[0] == "curl":
			want, dir = nil, ""
		case c.Argv[1] != "install":
			want = append(slices.Clone(base), "MISE_OFFLINE=1", "MISE_AUTO_INSTALL=0", "MISE_CACHE_PRUNE_AGE=0s", "MISE_DISABLE_UPDATE_WARNING=1")
		}
		limit := map[string]time.Duration{"install": 15 * time.Minute, "-fsSL": 10 * time.Minute}[c.Argv[1]]
		if c.Limit != max(limit, time.Minute) {
			t.Errorf("%q com limite %v", c.Argv, c.Limit)
		}
		seen[c.Argv[1]] = true
		if !slices.Equal(c.Env, want) || c.Dir != dir {
			t.Errorf("%q em %q com %q", c.Argv, c.Dir, c.Env)
		}
	}
	if len(seen) != 5 {
		t.Errorf("faltou chamada: %v", seen)
	}
}

func TestApplyDoZero(t *testing.T) {
	b := newBox(t)
	b.ok(b.apply(node22()))
	b.wantRan(curl, list, install22)
	info, err := b.FS.Stat(data + "/bin/mise")
	if err != nil || b.text(data+"/bin/mise") != exe || info.Mode() != 0o755 {
		t.Errorf("o mise ficou %v %v", info, err)
	}
	if info, err := b.FS.Stat(data + "/bin"); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("a pasta dele ficou %v %v", info, err)
	}
	// O shell muda por último.
	if want := []string{data + "/bin", data + "/bin/mise", "o node", bashrc}; !slices.Equal(b.writes, want) {
		t.Errorf("mudou %q, quer %q", b.writes, want)
	}
	// Repetir só olha.
	b.writes = nil
	b.ok(b.apply(node22()))
	b.wantRan(askVersion, list)
	if b.writes != nil {
		t.Errorf("a segunda vez mudou %q", b.writes)
	}
}

// Só se troca o que não serve.
func TestApplyParcial(t *testing.T) {
	for name, c := range map[string]struct {
		do  func(b *box)
		ran []string
	}{
		"outro mise":         {func(b *box) { b.answer["--version"] = resultOf("2025.1.0 x") }, []string{askVersion, curl, list}},
		"mise sem permissão": {func(b *box) { b.put(data+"/bin/mise", "velho", 0o600) }, []string{curl, list}},
		"node fora da faixa": {func(b *box) { b.have = []string{"20.1.0"} }, []string{askVersion, list, install22}},
	} {
		b := newBox(t).withMise("22.4.1")
		c.do(b)
		b.ok(b.apply(node22()))
		if got := b.ran(); !slices.Equal(got, c.ran) {
			t.Errorf("%s: rodou %q, quer %q", name, got, c.ran)
		}
		if info, err := b.FS.Stat(data + "/bin/mise"); err != nil || info.Mode() != 0o755 || b.text(data+"/bin/mise") != exe {
			t.Errorf("%s: o mise ficou %v %v", name, info, err)
		}
	}
}

// O pacote que não confere não é aberto nem gravado, e o mise que havia fica.
func TestPacoteRecusado(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(b *box)
		want string
	}{
		"outro hash": {func(b *box) { b.pkg = append(b.pkg, 'x') }, "outro SHA-256"},
		"sai da pasta": {func(b *box) {
			b.pkg = pack(b.t, entry{name: "../mise", body: "x"})
			b.trust()
		}, "sai da pasta"},
		"curl falha": {func(b *box) {
			b.answer["curl"] = host.Result{Code: 22, Stdout: b.pkg, Stderr: []byte("404")}
		}, `código 22: "404"`},
		"curl não abre": {func(b *box) { b.fail = "curl" }, errBoom.Error()},
		"arquitetura":   {func(b *box) { b.rel = pinned("arm64") }, "arquitetura não suportada"},
	} {
		for _, old := range []bool{false, true} {
			b := newBox(t)
			if old {
				b.withMise()
				b.answer["--version"] = resultOf("2025.1.0 x")
			}
			before := b.files()
			c.do(b)
			synctest.Test(t, func(t *testing.T) { refused(t, b.apply(node22()), c.want) }) // a espera entre as tentativas
			if after := b.files(); !slices.Equal(before, after) || b.writes != nil {
				t.Errorf("%s: mudou %q: %q", name, b.writes, after)
			}
		}
	}
}

// O install que falha volta como erro e não mexe no shell.
func TestInstallFalha(t *testing.T) {
	for _, c := range []struct {
		do   func(b *box)
		want string
	}{
		{func(b *box) { b.fail = "install" }, errBoom.Error()},
		{func(b *box) { b.answer["install"] = host.Result{Code: 1, Stderr: []byte("sem rede")} }, "sem rede"},
	} {
		b := newBox(t).withMise()
		c.do(b)
		refused(t, b.apply(node22()), c.want)
		if b.text(bashrc) != theirs {
			t.Errorf("mexeu no .bashrc: %q", b.text(bashrc))
		}
	}
}

// Morto em qualquer mudança, o host nunca fica com um arquivo pela metade no
// lugar, e a vez seguinte chega ao pedido sem deixar resto.
func TestQuedaEmCadaPasso(t *testing.T) {
	start := func() *box {
		b := newBox(t)
		b.ok(b.FS.MkdirAll(home+"/dot", 0o755))
		b.put(home+"/dot/rc", theirs, 0o600)
		b.links[bashrc] = home + "/dot/rc"
		b.put(zshrc, "z\n", 0o644)
		return b
	}
	clean := start()
	b := clean
	b.ok(b.apply(node22()))
	steps := b.n
	if steps != 5 {
		t.Fatalf("%d mudanças, quer 5: %q", steps, b.writes)
	}
	for at := 1; at <= steps; at++ {
		b := start()
		b.at = at
		if err := b.apply(node22()); !errors.Is(err, errDead) {
			t.Errorf("morte %d: %v", at, err)
		}
		for name, whole := range map[string][]string{
			data + "/bin/mise": {exe}, home + "/dot/rc": {theirs, theirs + "\n" + ours(t)}, zshrc: {"z\n", "z\n" + ours(t)},
		} {
			if got, err := b.FS.ReadFile(name); err == nil && !slices.Contains(whole, string(got)) {
				t.Errorf("morte %d: %s pela metade: %q", at, name, got)
			}
		}
		b.at = 0
		if err := b.apply(node22()); err != nil || !slices.Equal(b.files(), clean.files()) {
			t.Errorf("morte %d: a volta deixou %v\n  %s", at, err, strings.Join(b.files(), "\n  "))
		}
		if st, err := b.observe(node22()); err != nil || !maps.Equal(st.Spec, node22().Spec) {
			t.Errorf("morte %d: %+v %v", at, st, err)
		}
	}
}

func TestEfeitos(t *testing.T) {
	for _, e := range []domain.Effect{domain.EffectRead, domain.EffectStart, domain.EffectDestructive} {
		b := newBox(t)
		err := NewApplier(host.Ports{FS: b, Exec: b, Data: data, Home: home}).
			Apply(context.Background(), domain.Action{Effect: e, Resource: node22()})
		if (err == nil) != (e == domain.EffectRead) || b.calls != nil || b.writes != nil {
			t.Errorf("%s: %v, rodou %q", e, err, b.ran())
		}
	}
}

// O mise fixado é o do ADR 0028, item 3.
func TestMiseFixado(t *testing.T) {
	r := pinned("amd64")
	if r.version != "2026.12.14" || r.sum != "96d3df4db1da424866732d9b0c1b7341b9ecc7b8e683268b301369e7bd8321a3" ||
		path.Base(r.url) != fmt.Sprintf("mise-v%s-linux-x64.tar.gz", r.version) ||
		!strings.HasPrefix(r.url, "https://github.com/jdx/mise/releases/download/v"+r.version+"/") {
		t.Errorf("%+v", r)
	}
	// Os tetos do ADR e o do download, que tem de deixar passar os 70 MB dele.
	if maxPlain != 300_000_000 || maxPackage != 150_000_000 {
		t.Errorf("tetos %d e %d", maxPlain, maxPackage)
	}
}
