package linux

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	hostsFile  = "/etc/hosts"
	hostsBegin = "# devstack:begin"
	hostsEnd   = "# devstack:end"
	hostsAddr  = "127.0.0.1"
	mountsFile = "/proc/self/mountinfo"
)

// hostsText é o texto do arquivo partido pelo bloco do devstack.
type hostsText struct {
	before, after string
	found         bool
	names         []string // em ordem, sem repetição
	eol           string   // a quebra de linha do bloco
	// open é o bloco sem quebra depois da última linha. É como ele fica no fim
	// de um arquivo que não tinha a quebra final: a que vem antes dele também é
	// do bloco, e sai com ele.
	open bool
}

func eolOf(text string) string {
	if strings.HasSuffix(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// parseHosts recusa o que não dá para reescrever sem perder nada: dois blocos,
// bloco aberto e linha de dentro que não é do devstack.
func parseHosts(text string) (hostsText, error) {
	// Sem bloco, vale a última quebra do arquivo.
	h := hostsText{before: text, eol: eolOf(text[:strings.LastIndex(text, "\n")+1])}
	begin, end, pos, number := -1, -1, 0, 0
	bad := func(why string) (hostsText, error) {
		return hostsText{}, fmt.Errorf("%s, linha %d: %s: conserte o arquivo e repita", hostsFile, number, why)
	}
	for line := range strings.Lines(text) {
		number++
		switch strings.TrimSpace(line) {
		case hostsBegin:
			if begin >= 0 {
				return bad("há mais de um começo de bloco do devstack")
			}
			begin, h.eol = pos, eolOf(line)
		case hostsEnd:
			if begin < 0 || end >= 0 {
				return bad("há um fim de bloco do devstack sem começo")
			}
			end, h.open = pos+len(line), !strings.HasSuffix(line, "\n")
		default:
			if begin < 0 || end >= 0 {
				break
			}
			names, ok := hostNames(line)
			if !ok {
				return bad("dentro do bloco do devstack só cabem linhas \"" + hostsAddr + " <nome>.test\"")
			}
			h.names = append(h.names, names...)
		}
		pos += len(line)
	}
	if begin < 0 {
		return h, nil
	}
	if end < 0 {
		return bad("o bloco do devstack não tem fim")
	}
	slices.Sort(h.names)
	h.names = slices.Compact(h.names)
	h.found, h.before, h.after = true, text[:begin], text[end:]
	return h, nil
}

// hostNames lê uma linha de dentro do bloco; a vazia não tem nome.
func hostNames(line string) ([]string, bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return nil, true
	}
	bad := func(name string) bool { return checkDomain(name) != nil }
	if fields[0] != hostsAddr || len(fields) == 1 || slices.ContainsFunc(fields[1:], bad) {
		return nil, false
	}
	return fields[1:], true
}

// editHosts soma e tira nomes do bloco. Os bytes de fora não mudam, e sem
// mudança nos nomes o texto volta igual.
func editHosts(text string, add, remove []string) (string, error) {
	h, err := parseHosts(text)
	if err != nil {
		return "", err
	}
	names := slices.DeleteFunc(slices.Concat(h.names, add), func(n string) bool { return slices.Contains(remove, n) })
	slices.Sort(names)
	names = slices.Compact(names)
	if slices.Equal(names, h.names) {
		return text, nil
	}
	if len(names) == 0 {
		if h.open {
			h.before = strings.TrimSuffix(h.before, h.eol)
		}
		return h.before + h.after, nil
	}
	if !h.found && h.before != "" && !strings.HasSuffix(h.before, "\n") {
		h.before, h.open = h.before+h.eol, true
	}
	block := hostsBegin + h.eol
	for _, name := range names {
		block += hostsAddr + " " + name + h.eol
	}
	block += hostsEnd
	if !h.open {
		block += h.eol
	}
	return h.before + block + h.after, nil
}

func (r *reader) Hosts(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	text, err := r.readMaybe(hostsFile)
	if err != nil {
		return nil, fmt.Errorf("ler os nomes locais: %w", err)
	}
	h, err := parseHosts(string(text))
	return h.names, err
}

func (p *platform) EditHosts(ctx context.Context, add, remove []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, name := range slices.Concat(add, remove) {
		if err := checkDomain(name); err != nil {
			return err
		}
		if slices.Contains(add, name) && slices.Contains(remove, name) {
			return fmt.Errorf("%s está para somar e para tirar", name)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	old, err := p.readMaybe(hostsFile)
	if err != nil {
		return fmt.Errorf("ler os nomes locais: %w", err)
	}
	text, err := editHosts(string(old), add, remove)
	if err != nil || text == string(old) {
		return err
	}
	return p.writeHosts(ctx, string(old), text)
}

// writeHosts troca old por text, com o modo que o arquivo já tinha.
func (p *platform) writeHosts(ctx context.Context, old, text string) error {
	mode := fs.FileMode(0o644)
	info, err := p.fs.Stat(hostsFile)
	if err == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("gravar %s: %w", hostsFile, err)
	}
	inPlace, err := p.hostsInPlace()
	if err != nil {
		return fmt.Errorf("gravar %s: %w", hostsFile, err)
	}
	return p.writeRootBy(ctx, hostsFile, []byte(text), mode, func(ctx context.Context, staged string) error {
		// Outro programa, como o WSL, pode ter escrito no arquivo nesse meio-tempo.
		now, err := p.readMaybe(hostsFile)
		if err != nil {
			return fmt.Errorf("gravar %s: %w", hostsFile, err)
		}
		if string(now) != old {
			return fmt.Errorf("gravar %s: outro programa mudou o arquivo agora: repita", hostsFile)
		}
		if inPlace {
			return p.copyOver(ctx, staged, hostsFile)
		}
		return p.move(ctx, "gravar "+hostsFile, staged, hostsFile)
	})
}

// hostsInPlace diz se o arquivo é um ponto de montagem, como num container, em
// que o rename falha, ou um link, que o rename trocaria por um arquivo.
func (p *platform) hostsInPlace() (bool, error) {
	mounts, err := p.fs.ReadFile(mountsFile)
	if err != nil {
		return false, err
	}
	for line := range strings.Lines(string(mounts)) {
		// O quinto campo é o ponto de montagem.
		if fields := strings.Fields(line); len(fields) > 4 && fields[4] == hostsFile {
			return true, nil
		}
	}
	return p.isLink(hostsFile)
}

// copyOver escreve staged por cima de dest, sem trocar o arquivo. A cópia do
// conteúdo anterior fica na pasta de root até dar certo, e volta numa falha.
func (p *platform) copyOver(ctx context.Context, staged, dest string) error {
	what, saved := "gravar "+dest, backupName(dest)
	replace := func(ctx context.Context, from, to string) error {
		_, err := p.run(ctx, what, root(fileLimit, "cp", "--", from, to))
		return err
	}
	if err := replace(ctx, dest, saved); err != nil {
		return err
	}
	err := replace(ctx, staged, dest)
	after := context.WithoutCancel(ctx) // o que já começou termina
	if err == nil {
		if err := p.removeRoot(after, what, staged, saved); err != nil {
			return partial(dest+" foi gravado, mas sobraram cópias em "+newDir, err)
		}
		return nil
	}
	if errors.Is(err, host.ErrNoRoot) {
		return err
	}
	if undo := replace(after, saved, dest); undo != nil {
		return partial(dest+" pode ter ficado pela metade: o conteúdo anterior está em "+saved, errors.Join(err, undo))
	}
	return errors.Join(err, p.removeRoot(after, what, saved))
}
