package tool

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	blockBegin = "# devstack:begin mise"
	blockEnd   = "# devstack:end mise"
	leftover   = ".devstack-" // o começo do nome do temporário do FS real
)

// activation é o bloco, um texto só para o bash e o zsh: um arquivo pode servir
// aos dois. Mostra ao mise da pessoa os node do devstack, sem esconder os dela, salvo
// o shared_install_dirs do config.toml: a variável o vence, e quem o usa põe o valor
// nela antes do bloco. Sem o mise, ou noutro shell, não faz nada, também com set -eu.
func activation(home, data string) (string, error) {
	if strings.ContainsFunc(data, func(r rune) bool { return r < ' ' || r == 0x7f || r == ':' }) {
		return "", fmt.Errorf("a pasta de dados %q tem \":\" ou caractere de controle: mude o XDG_DATA_HOME", data)
	}
	// Com $HOME, o arquivo serve em outra máquina e não leva o nome da pessoa.
	rest, inside := strings.CutPrefix(data, path.Clean(home)+"/")
	at := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`").Replace(rest)
	if inside {
		at = "$HOME/" + at
	}
	return blockBegin + strings.ReplaceAll(`
if [ -x "@/bin/mise" ] && [ -n "${BASH_VERSION-}${ZSH_VERSION-}" ]; then
  case ":${MISE_SHARED_INSTALL_DIRS-}:" in
    *":@/mise/installs:"*) ;;
    *) export MISE_SHARED_INSTALL_DIRS="${MISE_SHARED_INSTALL_DIRS:+${MISE_SHARED_INSTALL_DIRS}:}@/mise/installs" ;;
  esac
  if [ -n "${BASH_VERSION-}" ]; then eval "$("@/bin/mise" activate bash)"; else eval "$("@/bin/mise" activate zsh)"; fi
fi
`, "@", at) + blockEnd + "\n", nil
}

// withBlock devolve o texto com o bloco dado, uma vez. Os bytes de fora dele não
// mudam; sem quebra no fim, o texto ganha uma antes do bloco. O bloco usa sempre
// \n: com \r\n, o shell não leria o "fi".
func withBlock(text, block string) (string, error) {
	var begins, ends []int // onde começa a linha do begin; onde acaba a do end
	at := 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		switch strings.TrimSpace(line) {
		case blockBegin:
			begins = append(begins, at)
		case blockEnd:
			ends = append(ends, at+len(line))
		}
		at += len(line)
	}
	if len(begins)+len(ends) == 0 {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		return text + block, nil
	}
	if len(begins) != 1 || len(ends) != 1 || ends[0] <= begins[0] {
		return "", fmt.Errorf("o bloco do mise se repete ou está pela metade; nada foi gravado: "+
			"deixe um bloco inteiro, de %q a %q, ou nenhum", blockBegin, blockEnd)
	}
	if text[begins[0]:ends[0]]+"\n" == block { // o editor tirou a última quebra
		return text, nil
	}
	return text[:begins[0]] + block + text[ends[0]:], nil
}

// rcFile é um arquivo de início, na pasta pessoal, e o que ele tem de virar.
type rcFile struct {
	path          string
	link, missing bool
	mode          fs.FileMode
	text, next    string
}

// rcFiles lê os arquivos de início da pessoa: o .bashrc sempre, também quando
// falta, e o .zshrc só se existe. É a existência, e não o $SHELL, que diz que ela
// usa o zsh.
func (d driver) rcFiles() ([]rcFile, error) {
	block, err := activation(d.home, d.data)
	if err != nil {
		return nil, err
	}
	entries, err := d.fs.ReadDir(d.home)
	if err != nil {
		return nil, err
	}
	var out []rcFile
	for _, name := range []string{".bashrc", ".zshrc"} {
		f := rcFile{path: path.Join(d.home, name), mode: 0o644}
		i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name })
		if f.missing = i < 0; !f.missing {
			f.link = entries[i].Type()&fs.ModeSymlink != 0
			if f.mode, f.text, err = readRC(d.fs, f.path); err != nil {
				return nil, err
			}
		} else if name == ".zshrc" {
			continue
		}
		if f.next, err = withBlock(f.text, block); err != nil {
			return nil, fmt.Errorf("%q: %w", f.path, err)
		}
		out = append(out, f)
	}
	return out, nil
}

// readRC lê um arquivo que existe, por si ou por um link. Ler um pipe não voltaria.
func readRC(ro host.ReadFS, name string) (fs.FileMode, string, error) {
	info, err := ro.Stat(name)
	if err != nil {
		return 0, "", fmt.Errorf("se %q é um link, o destino dele não se alcança: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return 0, "", fmt.Errorf("%q não é um arquivo comum", name)
	}
	text, err := ro.ReadFile(name)
	return info.Mode().Perm(), string(text), err
}

// rcToWrite são os arquivos sem o bloco certo. Recusa o que a pessoa fechou para
// escrita: a troca por renomeação passaria por cima disso.
func (a applier) rcToWrite() ([]rcFile, error) {
	files, err := a.rcFiles()
	files = slices.DeleteFunc(files, func(f rcFile) bool { return f.next == f.text })
	for _, f := range files {
		if f.mode&0o200 == 0 {
			return nil, fmt.Errorf("%q está só para leitura e falta nele o bloco do mise: rode chmod u+w nele e repita", f.path)
		}
	}
	return files, err
}

// activate grava o bloco onde ele falta.
func (a applier) activate(ctx context.Context) error {
	files, err := a.rcToWrite()
	for i := 0; err == nil && i < len(files); i++ {
		err = a.save(ctx, files[i])
	}
	return err
}

// save grava no arquivo de verdade: no nome do link, poria um arquivo no lugar
// dele. A porta FS não lê link, e quem lê é o readlink; ela também não mostra o
// grupo nem o hardlink, e a troca por renomeação perde os dois.
func (a applier) save(ctx context.Context, f rcFile) error {
	name := f.path
	if f.link {
		said, err := a.output(ctx, host.Call{Argv: []string{"readlink", "-f", "--", f.path}, Limit: lookLimit})
		if err != nil {
			return err
		}
		name = strings.TrimSuffix(said, "\n")
	}
	// O que sobrou de um processo morto é o começo deste mesmo texto.
	left := sweep(a.rw.FS, path.Dir(name), func(left []byte) bool { return strings.HasPrefix(f.next, string(left)) })
	mode, text, err := readRC(a.rw.FS, name)
	switch {
	case left != nil:
		return left
	case f.missing && errors.Is(err, fs.ErrNotExist): // continua sem existir
	case err != nil:
		return err
	case text == f.next: // os dois nomes dão no mesmo arquivo
		return nil
	case mode != f.mode || text != f.text:
		return fmt.Errorf("%q mudou enquanto o devstack o lia; nada foi gravado: repita", f.path)
	}
	return a.rw.FS.WriteFile(name, []byte(f.next), f.mode)
}

// sweep apaga de dir os temporários do FS real que um processo morto deixou e
// que ours reconhece.
func sweep(fsys host.FS, dir string, ours func([]byte) bool) error {
	entries, err := fsys.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, e := range entries {
		number, found := strings.CutPrefix(e.Name(), leftover)
		if !found || number == "" || strings.Trim(number, "0123456789") != "" || !e.Type().IsRegular() {
			continue
		}
		name := path.Join(dir, e.Name())
		if left, err := fsys.ReadFile(name); err == nil && ours(left) {
			if err := fsys.Remove(name); err != nil {
				return err
			}
		}
	}
	return err
}
