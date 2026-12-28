package linux

import (
	"bytes"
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
	hostsFile  = "/etc/hosts"
	hostsBegin = "# devstack:begin"
	hostsEnd   = "# devstack:end"
	hostsAddr  = "127.0.0.1"
	mountsFile = "/proc/self/mountinfo"

	// Os dois textos de uma escrita no lugar: o anterior e o novo. Todos os leem,
	// como o arquivo. O anterior só existe enquanto ela não foi conferida.
	hostsSaved = "/etc/devstack/hosts.antes"
	hostsNext  = "/etc/devstack/hosts.novo"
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

// Hosts não devolve nome nenhum enquanto há uma escrita no lugar por conferir:
// o arquivo pode estar cortado, e é o pedido de novo dos nomes que o conserta.
func (r *reader) Hosts(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	unfinished, err := r.exists(hostsSaved)
	if err != nil {
		return nil, fmt.Errorf("ler os nomes locais: %w", err)
	}
	if unfinished {
		return nil, nil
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
	if err := p.settleHosts(ctx, false); err != nil {
		return err
	}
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
	// moveTo leva a cópia de root a dest, se ninguém, como o WSL, escreveu no
	// /etc/hosts nesse meio-tempo.
	moveTo := func(dest string) func(context.Context, string) error {
		return func(ctx context.Context, staged string) error {
			now, err := p.readMaybe(hostsFile)
			if err != nil {
				return fmt.Errorf("gravar %s: %w", hostsFile, err)
			}
			if string(now) != old {
				return fmt.Errorf("gravar %s: outro programa mudou o arquivo agora: repita", hostsFile)
			}
			return p.move(ctx, "gravar "+dest, staged, dest)
		}
	}
	if !inPlace {
		return p.writeRootBy(ctx, hostsFile, []byte(text), mode, moveTo(hostsFile))
	}
	err = p.writeRoot(ctx, hostsNext, []byte(text), 0o644)
	if err == nil {
		err = p.writeRootBy(ctx, hostsSaved, []byte(old), 0o644, moveTo(hostsSaved))
	}
	if err == nil {
		err = p.copyHosts(ctx, hostsNext)
	}
	if errors.Is(err, host.ErrNoRoot) {
		return err // o arquivo não mudou; as cópias saem na próxima vez
	}
	if undo := p.settleHosts(context.WithoutCancel(ctx), err != nil); undo != nil {
		return partial("a gravação de "+hostsFile+" não terminou", errors.Join(err, undo))
	}
	return err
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

// copyHosts escreve from por cima do /etc/hosts, sem trocar o arquivo, e relê.
func (p *platform) copyHosts(ctx context.Context, from string) error {
	what := "gravar " + hostsFile
	if _, err := p.run(ctx, what, root(fileLimit, "cp", "--", from, hostsFile)); err != nil {
		return err
	}
	now, errNow := p.fs.ReadFile(hostsFile)
	want, errWant := p.fs.ReadFile(from)
	if err := errors.Join(errNow, errWant); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if !bytes.Equal(now, want) {
		return fmt.Errorf("%s: o cp terminou, e o conteúdo não é o de %s", what, from)
	}
	return nil
}

// settleHosts encerra a escrita no lugar que parou: o arquivo inteiro fica, o
// cortado volta ao texto anterior, e as cópias saem. Com undo, o novo inteiro
// também volta. O arquivo que não é nenhum dos dois textos, nem o começo de um,
// foi mudado por alguém: é erro, sem escrever.
func (p *platform) settleHosts(ctx context.Context, undo bool) error {
	now, errNow := p.readMaybe(hostsFile)
	saved, errSaved := p.readMaybe(hostsSaved) // nil é não existir
	next, errNext := p.readMaybe(hostsNext)
	if err := errors.Join(errNow, errSaved, errNext); err != nil {
		return fmt.Errorf("ler os nomes locais: %w", err)
	}
	var copies []string
	if saved != nil {
		copies = append(copies, hostsSaved)
	}
	if next != nil {
		copies = append(copies, hostsNext)
	}
	if len(copies) == 0 {
		return nil
	}
	if err := p.checkHostsCopies(ctx, copies); err != nil {
		return err
	}
	switch {
	case saved == nil, bytes.Equal(now, saved), !undo && bytes.Equal(now, next):
		return p.dropHostsCopies(ctx)
	case !bytes.HasPrefix(saved, now) && !bytes.HasPrefix(next, now):
		return fmt.Errorf("uma gravação de %s parou no meio, e depois o arquivo mudou: deixe nele o que vale, "+
			"olhando o conteúdo anterior em %s, apague essa cópia e repita", hostsFile, hostsSaved)
	}
	if err := p.copyHosts(ctx, hostsSaved); err != nil {
		if errors.Is(err, host.ErrNoRoot) {
			return err
		}
		return fmt.Errorf("%s pode estar pela metade: o conteúdo anterior está em %s: %w", hostsFile, hostsSaved, err)
	}
	if err := p.dropHostsCopies(ctx); err != nil {
		return partial(hostsFile+" voltou ao conteúdo anterior", err)
	}
	return nil
}

// checkHostsCopies confere a pasta das cópias, como a writeRoot, e as que
// existem: um link levaria outro arquivo ao /etc/hosts.
func (p *platform) checkHostsCopies(ctx context.Context, copies []string) error {
	what := "conferir as cópias de " + hostsFile
	if err := p.rootDirs(ctx, what, path.Dir(hostsSaved)); err != nil {
		return err
	}
	lines, err := p.statRoot(ctx, what, copies...)
	if err != nil {
		return err
	}
	for i, line := range lines {
		if perm, ok := ownedByRoot(line, "regular file", "regular empty file"); !ok || perm&0o022 != 0 {
			return fmt.Errorf("%s: %s tem de ser um arquivo comum de root, sem escrita para grupo ou outros, e é %q: "+
				"confira o %s, apague a cópia e repita", what, copies[i], clean(line), hostsFile)
		}
	}
	return nil
}

// dropHostsCopies apaga primeiro a que diz que há uma escrita por conferir.
func (p *platform) dropHostsCopies(ctx context.Context) error {
	return p.removeRoot(ctx, "apagar as cópias de "+hostsFile, hostsSaved, hostsNext)
}
