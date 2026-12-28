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

// activation é o bloco do arquivo de início do shell. Sem o mise no lugar, a
// linha não faz nada, e o shell da pessoa abre sem erro.
// escolha do executor: o ADR 0028 mostra só o eval, com "bash". O teste do
// arquivo é para o shell abrir, e o .zshrc recebe a ativação do zsh.
func activation(mise, shell string) (string, error) {
	if strings.ContainsFunc(mise, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "", fmt.Errorf("o caminho %q tem um caractere de controle, e não cabe no arquivo do shell", mise)
	}
	quoted := "'" + strings.ReplaceAll(mise, "'", `'\''`) + "'"
	return fmt.Sprintf("%s\nif [ -x %s ]; then eval \"$(%s activate %s)\"; fi\n%s\n",
		blockBegin, quoted, quoted, shell, blockEnd), nil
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
	path       string
	link       bool
	mode       fs.FileMode
	text, next string
}

// rcFiles lê os arquivos de início da pessoa: o .bashrc sempre, também quando
// falta, e o .zshrc só se existe. É a existência, e não o $SHELL, que diz que ela
// usa o zsh.
func (d driver) rcFiles() ([]rcFile, error) {
	entries, err := d.fs.ReadDir(d.home)
	if err != nil {
		return nil, err
	}
	var out []rcFile
	for _, c := range []struct{ name, shell string }{{".bashrc", "bash"}, {".zshrc", "zsh"}} {
		f := rcFile{path: path.Join(d.home, c.name), mode: 0o644}
		i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == c.name })
		if i < 0 && c.shell != "bash" {
			continue
		}
		if i >= 0 {
			f.link = entries[i].Type()&fs.ModeSymlink != 0
			if f.mode, f.text, err = readRC(d.fs, f.path); err != nil {
				return nil, err
			}
		}
		block, err := activation(misePath(d.data), c.shell)
		if err != nil {
			return nil, err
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

// activate grava o bloco onde ele falta, no arquivo de verdade: gravar no nome do
// link poria um arquivo no lugar dele.
func (a applier) activate(ctx context.Context) error {
	files, err := a.rcToWrite()
	if err != nil {
		return err
	}
	for _, f := range files {
		name := f.path
		if f.link {
			if name, err = a.target(ctx, f); err != nil {
				return err
			}
		}
		// O que sobrou de um processo morto é o começo deste mesmo texto.
		ours := func(left []byte) bool { return strings.HasPrefix(f.next, string(left)) }
		if err := sweep(a.rw.FS, path.Dir(name), ours); err != nil {
			return err
		}
		if err := a.rw.FS.WriteFile(name, []byte(f.next), f.mode); err != nil {
			return err
		}
	}
	return nil
}

// target é o arquivo no fim do link, que tem de ser o que foi lido por ele. A
// porta FS não lê link; quem lê é o readlink.
func (a applier) target(ctx context.Context, f rcFile) (string, error) {
	said, err := a.output(ctx, host.Call{Argv: []string{"readlink", "-f", "--", f.path}, Limit: lookLimit})
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(said, "\n")
	mode, text, err := readRC(a.rw.FS, name)
	if err == nil && (mode != f.mode || text != f.text) {
		err = fmt.Errorf("%q mudou enquanto o devstack o lia; nada foi gravado: repita", f.path)
	}
	return name, err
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
