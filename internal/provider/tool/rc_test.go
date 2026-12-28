package tool

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
)

// block é o bloco inteiro, com a pasta de dados dentro da pessoal.
const block = `# devstack:begin mise
if [ -x "$HOME/d/bin/mise" ] && [ -n "${BASH_VERSION-}${ZSH_VERSION-}" ]; then
  case ":${MISE_SHARED_INSTALL_DIRS-}:" in
    *":$HOME/d/mise/installs:"*) ;;
    *) export MISE_SHARED_INSTALL_DIRS="${MISE_SHARED_INSTALL_DIRS:+${MISE_SHARED_INSTALL_DIRS}:}$HOME/d/mise/installs" ;;
  esac
  if [ -n "${BASH_VERSION-}" ]; then eval "$("$HOME/d/bin/mise" activate bash)"; else eval "$("$HOME/d/bin/mise" activate zsh)"; fi
fi
# devstack:end mise
`

func TestBloco(t *testing.T) {
	old := "# devstack:begin mise\neval velho\n# devstack:end mise\n"
	bare := strings.TrimSuffix(block, "\n")
	for name, c := range map[string]struct{ text, want string }{
		"vazio":                   {"", block},
		"acrescenta":              {"a\n", "a\n" + block},
		"sem quebra no fim":       {"a", "a\n" + block},
		"bloco velho no meio":     {"a\n" + old + "b", "a\n" + block + "b"},
		"bloco certo":             {"a\n" + block + "b", "a\n" + block + "b"},
		"bloco certo sem quebra":  {"a\n" + bare, "a\n" + bare},
		"crlf":                    {"a\r\nb\r\n", "a\r\nb\r\n" + block},
		"crlf sem quebra no fim":  {"a\r\nb", "a\r\nb\n" + block},
		"bloco em crlf":           {"a\r\n" + strings.ReplaceAll(block, "\n", "\r\n") + "b\r\n", "a\r\n" + block + "b\r\n"},
		"marca citada":            {"echo '" + blockBegin + "'\n", "echo '" + blockBegin + "'\n" + block},
		"marca de outro programa": {"# devstack:begin mise2\n", "# devstack:begin mise2\n" + block},
		"bytes que não são utf-8": {"\xff\x00\n", "\xff\x00\n" + block},
		"linhas em branco no fim": {"a\n\n\n", "a\n\n\n" + block},
		"bloco velho com recuo":   {"  " + old + "b\n", block + "b\n"},
		"dois blocos":             {block + "a\n" + block, ""},
		"sem fim":                 {"a\n" + blockBegin + "\nb\n", ""},
		"sem começo":              {"a\n" + blockEnd + "\nb\n", ""},
		"fim antes do começo":     {blockEnd + "\n" + blockBegin + "\n", ""},
		"dois começos e um fim":   {blockBegin + "\n" + block, ""},
		"um começo e dois fins":   {block + blockEnd + "\n", ""},
	} {
		got, err := withBlock(c.text, block)
		if (err != nil) != (c.want == "") || got != c.want {
			t.Errorf("%s: %q %v, quer %q", name, got, err, c.want)
			continue
		}
		if err != nil {
			continue
		}
		if again, err := withBlock(got, block); err != nil || again != got {
			t.Errorf("%s: a segunda vez mudou para %q (%v)", name, again, err)
		}
	}
}

// O caminho usa $HOME quando a pasta de dados está dentro da pessoal.
func TestAtivacao(t *testing.T) {
	if got, err := activation("/h", "/h/d"); err != nil || got != block {
		t.Errorf("%q %v", got, err)
	}
	for _, c := range [][3]string{
		{"/h/", "/h/d", "$HOME/d"},
		{"/h", "/h2/d", "/h2/d"},
		{"/h", "/d/h/d", "/d/h/d"},
		{"/", "/d", "/d"},
		{"/h", "/h/a $(x)`y`\"z'\\", "$HOME/a \\$(x)\\`y\\`\\\"z'\\\\"},
	} {
		got, err := activation(c[0], c[1])
		if want := strings.ReplaceAll(block, "$HOME/d", c[2]); err != nil || got != want {
			t.Errorf("%q: %q %v, quer %q", c, got, err, want)
		}
	}
	for _, bad := range []string{"/h/a\nb", "/h/a\rb", "/h/a\x7fb", "/h/a:b"} {
		_, err := activation("/h", bad)
		refused(t, err, fmt.Sprintf("%q", bad))
	}
}

// A pasta de dados com ":" é erro antes de qualquer efeito.
func TestPastaDeDadosComDoisPontos(t *testing.T) {
	b := newBox(t)
	b.data = home + "/a:b"
	_, seen := b.observe(node22())
	refused(t, seen, b.data)
	refused(t, b.apply(node22()), b.data)
	if b.calls != nil || b.writes != nil {
		t.Errorf("rodou %q, gravou %q", b.ran(), b.writes)
	}
}

func ours(t *testing.T) string {
	t.Helper()
	b, err := activation(home, data)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Os arquivos do shell depois do Apply: conteúdo, modo e o que não se toca.
func TestArquivosDoShell(t *testing.T) {
	const dot = home + "/dot"
	for name, c := range map[string]struct {
		prepare func(b *box)
		want    map[string]string // o arquivo com o modo, e o começo dele
	}{
		"só o bashrc":  {func(*box) {}, map[string]string{bashrc + " -rw-r-----": theirs + "\n"}},
		"sem o bashrc": {func(b *box) { b.ok(b.FS.Remove(bashrc)) }, map[string]string{bashrc + " -rw-r--r--": ""}},
		"com o zshrc":  {func(b *box) { b.put(zshrc, "z\n", 0o600) }, map[string]string{bashrc + " -rw-r-----": theirs + "\n", zshrc + " -rw-------": "z\n"}},
		"bashrc é um link": {func(b *box) {
			b.ok(b.FS.MkdirAll(dot, 0o755))
			b.put(dot+"/rc", "do dotfiles\r\n", 0o600)
			b.links[bashrc] = dot + "/rc"
		}, map[string]string{dot + "/rc -rw-------": "do dotfiles\r\n"}},
		"os dois são links do mesmo": {func(b *box) {
			b.ok(b.FS.MkdirAll(dot, 0o755))
			b.put(dot+"/rc", "os dois\n", 0o600)
			b.put(zshrc, "", 0o644)
			b.links[bashrc], b.links[zshrc] = dot+"/rc", dot+"/rc"
		}, map[string]string{dot + "/rc -rw-------": "os dois\n"}},
		"o zshrc é link do bashrc": {func(b *box) {
			b.put(zshrc, "", 0o644)
			b.links[zshrc] = bashrc
		}, map[string]string{bashrc + " -rw-r-----": theirs + "\n"}},
	} {
		b := newBox(t).withMise("22.1.0")
		c.prepare(b)
		if err := b.apply(node22()); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for file, start := range c.want {
			target, mode, _ := strings.Cut(file, " ")
			info, err := b.FS.Stat(target)
			b.ok(err)
			if got := b.text(target); got != start+ours(t) || info.Mode().String() != mode {
				t.Errorf("%s: %s %v ficou %q", name, target, info.Mode(), got)
			}
		}
		if len(b.writes) != len(c.want) {
			t.Errorf("%s: gravou %q, quer uma vez cada arquivo", name, b.writes)
		}
		if _, err := b.FS.Stat(zshrc); err == nil && name != "com o zshrc" && b.links[zshrc] == "" {
			t.Errorf("%s: criou o .zshrc", name)
		}
		// De novo, nada muda.
		b.writes = nil
		if st, err := b.observe(node22()); err != nil || !st.Exists || st.Spec["min"] != "22" {
			t.Errorf("%s: depois do Apply, %+v %v", name, st, err)
		}
		if err := b.apply(node22()); err != nil || b.writes != nil {
			t.Errorf("%s: a segunda vez gravou %q (%v)", name, b.writes, err)
		}
	}
}

// O arquivo do shell que não se pode gravar é erro antes de baixar.
func TestArquivoDoShellRecusado(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(b *box)
		want    string
		observe bool // o Observe também recusa
	}{
		"só leitura":       {func(b *box) { b.put(bashrc, "a\n", 0o444) }, "chmod u+w", false},
		"zshrc só leitura": {func(b *box) { b.put(zshrc, "a\n", 0o400) }, "chmod u+w", false},
		"sem fim":          {func(b *box) { b.put(bashrc, blockBegin+"\n", 0o644) }, "pela metade", true},
		"dois no zshrc":    {func(b *box) { b.put(zshrc, block+block, 0o644) }, "se repete", true},
		"pipe":             {func(b *box) { b.pipe = bashrc }, "não é um arquivo comum", true},
		"link pendente":    {func(b *box) { b.links[bashrc] = home + "/sumiu" }, "se \"" + bashrc + "\" é um link", true},
		"pasta": {func(b *box) {
			b.ok(b.FS.Remove(bashrc))
			b.ok(b.FS.MkdirAll(bashrc, 0o755))
		}, "não é um arquivo comum", true},
	} {
		b := newBox(t)
		c.prepare(b)
		before := b.files()
		refused(t, b.apply(node22()), c.want)
		if after := b.files(); b.calls != nil || b.writes != nil || !slices.Equal(before, after) {
			t.Errorf("%s: rodou %q, gravou %q", name, b.ran(), b.writes)
		}
		_, err := b.observe(node22())
		if c.observe {
			refused(t, err, c.want)
		} else if err != nil {
			t.Errorf("%s: o Observe recusou: %v", name, err)
		}
	}
	// Com o bloco certo, o arquivo fechado não atrapalha.
	b := newBox(t).withMise("22.1.0")
	b.put(bashrc, ours(t), 0o444)
	b.ok(b.apply(node22()))
}

// O link que muda entre a leitura e a gravação não perde o que a pessoa escreveu.
func TestLinkQueMudou(t *testing.T) {
	b := newBox(t).withMise("22.1.0")
	b.links[bashrc] = home + "/rc"
	b.put(home+"/rc", "a\n", 0o644)
	b.put(home+"/outro", "b\n", 0o644)
	for said, want := range map[string]string{home + "/outro\n": "mudou enquanto", "\n": "destino", home + "/sumiu\n": "destino"} {
		b.answer["readlink"] = resultOf(said)
		refused(t, b.apply(node22()), want)
	}
	if b.text(home+"/rc") != "a\n" || b.text(home+"/outro") != "b\n" || b.writes != nil {
		t.Errorf("gravou %q: %q", b.writes, b.files())
	}
}

// O que a pessoa gravou depois da leitura não se perde: nem no arquivo comum, nem
// no que não existia.
func TestArquivoQueMudou(t *testing.T) {
	for _, missing := range []bool{false, true} {
		b := newBox(t).withMise("22.1.0")
		at := "ler " + bashrc
		if missing {
			b.ok(b.FS.Remove(bashrc))
			at = "listar " + home
		}
		n := 0
		b.spy = func(what string) {
			// A primeira leitura é a da recusa antes de baixar.
			if what == at {
				if n++; n == 2 {
					b.put(bashrc, "escrito agora\n", 0o644)
				}
			}
		}
		refused(t, b.apply(node22()), "mudou enquanto")
		if b.text(bashrc) != "escrito agora\n" || b.writes != nil {
			t.Errorf("sem o arquivo no começo: %v; gravou %q: %q", missing, b.writes, b.text(bashrc))
		}
	}
}

// O modo que a pessoa mudou depois da leitura também não se perde.
func TestModoQueMudou(t *testing.T) {
	b := newBox(t).withMise("22.1.0")
	n := 0
	b.spy = func(what string) {
		if what == "ler "+bashrc {
			if n++; n == 2 {
				b.put(bashrc, theirs, 0o600)
			}
		}
	}
	refused(t, b.apply(node22()), "mudou enquanto")
	if info, err := b.FS.Stat(bashrc); err != nil || info.Mode() != 0o600 || b.writes != nil {
		t.Errorf("ficou %v %v, gravou %q", info, err, b.writes)
	}
}

// Só sai o temporário que o devstack deixou.
func TestTemporarioDeOutro(t *testing.T) {
	b := newBox(t).withMise("22.1.0")
	next := theirs + "\n" + ours(t)
	keep := map[string]string{".devstack-9": "de outro", ".devstack-": next, ".devstack-1x": next, "x.devstack-1": next, ".devstack-6": next}
	for name, text := range keep {
		b.put(path.Join(home, name), text, 0o600)
	}
	b.links[home+"/.devstack-6"] = home + "/.devstack-6" // é um link
	b.put(home+"/.devstack-77", next[:20], 0o600)
	b.put(home+"/.devstack-78", "", 0o600)
	b.ok(b.FS.MkdirAll(home+"/.devstack-5", 0o755))
	b.put(data+"/bin/.devstack-3", "meio mise", 0o600)
	b.ok(b.apply(node22()))
	for name, text := range keep {
		if got := b.text(path.Join(home, name)); got != text {
			t.Errorf("%s ficou %q", name, got)
		}
	}
	for _, gone := range []string{home + "/.devstack-77", home + "/.devstack-78", data + "/bin/.devstack-3"} {
		if _, err := b.FS.Stat(gone); err == nil {
			t.Errorf("%s ficou", gone)
		}
	}
	if info, err := b.FS.Stat(home + "/.devstack-5"); err != nil || info.Mode()&fs.ModeDir == 0 {
		t.Errorf("apagou a pasta: %v", err)
	}
}
