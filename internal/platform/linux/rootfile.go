package linux

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

// newDir é onde a cópia de root espera a conferência. Só root entra nela:
// nem o modo que o install dá ao arquivo no meio da cópia (com -D, o do uutils
// passa por 0644), nem o que um link no temporário trouxer, chega a mais alguém.
const newDir = "/etc/devstack/.novo"

// writeRoot grava data em dest, com o modo pedido e de root:root. A pasta de
// dest é do sistema; a que falta nasce 0755 de root. Numa falha, dest fica como
// estava.
//
// O temporário mora na pasta da pessoa, e outro processo dela pode trocá-lo até
// o install o ler, também por um link para um arquivo que só root lê. Por isso
// o install não escreve em dest: ele copia para newDir, o conteúdo dessa cópia
// é conferido, e só então ela vai ao lugar, já com o dono e o modo finais.
//
// data pode ser uma chave: não vai a argv nem a erro (ADR 0004).
func (p *platform) writeRoot(ctx context.Context, dest string, data []byte, mode fs.FileMode) error {
	return p.writeRootBy(ctx, dest, data, mode, func(ctx context.Context, staged string) error {
		return p.move(ctx, "gravar "+dest, staged, dest)
	})
}

// writeRootBy é a writeRoot com o último passo de quem chama: put leva a cópia
// já conferida ao destino, e numa falha a cópia é apagada.
func (p *platform) writeRootBy(ctx context.Context, dest string, data []byte, mode fs.FileMode,
	put func(ctx context.Context, staged string) error) (err error) {
	if !path.IsAbs(dest) || path.Clean(dest) != dest || dest == "/" {
		return fmt.Errorf("gravar como root: destino inválido: %q", dest)
	}
	if mode&^fs.ModePerm != 0 {
		return fmt.Errorf("gravar %s: modo inválido: %v", dest, mode)
	}
	what := "gravar " + dest
	if err := p.rootDirs(ctx, what, path.Dir(dest)); err != nil {
		return err
	}
	// O nome é fixo por destino: a sobra de um processo morto é regravada e
	// apagada na próxima vez.
	tmp := p.tempName(dest)
	if err := p.fs.MkdirAll(path.Dir(tmp), 0o700); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	defer func() {
		_, dropErr := p.dropTemps()
		err = errors.Join(err, dropErr)
	}()
	if err := p.fs.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return p.placeRoot(ctx, what, tmp, mode, func(staged string) error {
		if err := p.checkStaged(ctx, what, staged, sha256.Sum256(data)); err != nil {
			return err
		}
		return put(ctx, staged)
	})
}

const stagePrefix = "root-"

// stageName dá o nome da cópia de dest: único por destino e de tamanho fixo,
// porque o caminho inteiro num nome só pode passar do limite de 255 bytes.
func stageName(dest string) string {
	sum := sha256.Sum256([]byte(dest))
	return stagePrefix + hex.EncodeToString(sum[:16])
}

// backupName é onde o conteúdo anterior de dest espera, também só para root.
func backupName(dest string) string { return path.Join(newDir, stageName(dest)+".antes") }

func (p *platform) tempName(dest string) string { return path.Join(p.data, "tmp", stageName(dest)) }

// dropTemps apaga todo temporário que sobrou na pasta da pessoa, e diz se havia
// algum: os nossos e os do FS.WriteFile, que grava antes num arquivo oculto de
// nome sorteado. Quem chama tem a trava do install: nenhum está em uso.
// escolha do executor: vale todo arquivo oculto, porque o prefixo exato é do
// host/real, e repeti-lo aqui seria uma segunda fonte.
func (p *platform) dropTemps() (dropped bool, err error) {
	dir := path.Dir(p.tempName(""))
	entries, err := p.fs.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("listar os temporários: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(e.Name(), stagePrefix) {
			continue
		}
		dropped = true
		err = errors.Join(err, p.fs.Remove(path.Join(dir, e.Name())))
	}
	return dropped, err
}

// rootDirs deixa prontas a newDir, já conferida, e a pasta do destino.
func (p *platform) rootDirs(ctx context.Context, what, dir string) error {
	if err := p.makeDirs(ctx, what, newDir, 0o700); err != nil {
		return err
	}
	if err := p.checkDirs(ctx, what); err != nil {
		return err
	}
	return p.makeDirs(ctx, what, dir, 0o755)
}

// checkDirs confere a newDir e a pasta acima dela: quem escreve na de cima
// troca a de baixo por outra.
func (p *platform) checkDirs(ctx context.Context, what string) error {
	parent := path.Dir(newDir)
	lines, err := p.statRoot(ctx, what, parent, newDir)
	if err != nil {
		return err
	}
	if perm, ok := ownedByRoot(lines[0], "directory"); !ok || perm&0o022 != 0 {
		return fmt.Errorf("%s: %s tem de ser uma pasta de root, sem escrita para grupo ou outros, e é %q: "+
			"rode sudo chown root:root %s e sudo chmod go-w %s, ou apague-a se não for uma pasta, e repita",
			what, parent, clean(lines[0]), parent, parent)
	}
	if perm, ok := ownedByRoot(lines[1], "directory"); !ok || perm != 0o700 {
		return fmt.Errorf("%s: %s tem de ser uma pasta de root com modo 0700, e é %q: rode sudo rm -rf %s e repita",
			what, newDir, clean(lines[1]), newDir)
	}
	return nil
}

// statRoot dá uma linha tipo:modo:uid por nome. O stat não segue link.
func (p *platform) statRoot(ctx context.Context, what string, names ...string) ([]string, error) {
	out, err := p.run(ctx, what, root(fileLimit, append([]string{"stat", "-c", "%F:%a:%u", "--"}, names...)...))
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != len(names) {
		return nil, fmt.Errorf("%s: saída inesperada do stat: %q", what, clean(out))
	}
	return lines, nil
}

// ownedByRoot lê uma linha do statRoot. ok é ser de root e de um dos tipos. O
// setgid, que a pasta herda da de cima, não entra em perm.
func ownedByRoot(line string, kinds ...string) (perm fs.FileMode, ok bool) {
	parts := strings.Split(line, ":")
	if len(parts) != 3 || !slices.Contains(kinds, parts[0]) || parts[2] != "0" {
		return 0, false
	}
	mode, err := strconv.ParseUint(parts[1], 8, 32)
	return fs.FileMode(mode) & fs.ModePerm, err == nil
}

// makeDirs cria dir e as pastas que faltam acima dela, uma por vez: o install
// só aplica o modo e o dono à última, e as outras sairiam com a umask. A que já
// existe fica como está. mode é o de dir; as de cima são 0755.
func (p *platform) makeDirs(ctx context.Context, what, dir string, mode fs.FileMode) error {
	var missing []string
	for d := dir; d != "/"; d = path.Dir(d) {
		info, err := p.fs.Stat(d)
		if err == nil && !info.IsDir() {
			return fmt.Errorf("%s: %s não é uma pasta", what, d)
		}
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s: %w", what, err)
		}
		missing = append(missing, d)
	}
	for _, d := range slices.Backward(missing) {
		m := fs.FileMode(0o755)
		if d == dir {
			m = mode
		}
		if _, err := p.run(ctx, what, root(fileLimit,
			"install", "-d", "-m", octal(m), "-o", "root", "-g", "root", "--", d)); err != nil {
			return err
		}
	}
	return nil
}

func octal(mode fs.FileMode) string { return fmt.Sprintf("%04o", mode) }

// move troca dest por from, por rename.
func (p *platform) move(ctx context.Context, what, from, dest string) error {
	_, err := p.run(ctx, what, root(fileLimit, "mv", "-fT", "--", from, dest))
	return err
}

// removeRoot apaga os arquivos na ordem dada; o que não existe não é erro.
func (p *platform) removeRoot(ctx context.Context, what string, files ...string) error {
	_, err := p.run(ctx, what, root(fileLimit, append([]string{"rm", "-f", "--"}, files...)...))
	return err
}

// partial é o erro de quem já mudou alguma coisa. ErrNoRoot diz ao state que
// nada mudou (ADR 0010): dele, só o texto passa.
func partial(done string, err error) error {
	if errors.Is(err, host.ErrNoRoot) {
		return fmt.Errorf("%s: %s", done, err.Error())
	}
	return fmt.Errorf("%s: %w", done, err)
}

// placeRoot copia tmp para newDir e chama put com a cópia.
func (p *platform) placeRoot(ctx context.Context, what, tmp string, mode fs.FileMode, put func(staged string) error) error {
	staged := path.Join(newDir, path.Base(tmp))
	_, err := p.run(ctx, what, root(fileLimit,
		"install", "-m", octal(mode), "-o", "root", "-g", "root", "--", tmp, staged))
	if errors.Is(err, host.ErrNoRoot) {
		return err // nada rodou: não há cópia para apagar
	}
	if err == nil {
		err = put(staged)
	}
	if err == nil {
		return nil
	}
	// A limpeza roda também quando a falha é o cancelamento. O ErrNoRoot dela não
	// diz nada do destino, que o put pode ter mudado.
	if rmErr := p.removeRoot(context.WithoutCancel(ctx), "apagar "+staged, staged); rmErr != nil {
		return errors.Join(err, partial("sobrou uma cópia", rmErr))
	}
	return err
}

// checkStaged confere o conteúdo da cópia de root.
func (p *platform) checkStaged(ctx context.Context, what, staged string, want [sha256.Size]byte) error {
	out, err := p.run(ctx, what, root(fileLimit, "sha256sum", "--", staged))
	if err != nil {
		return err
	}
	if got, _, _ := strings.Cut(strings.TrimSpace(out), " "); got != hex.EncodeToString(want[:]) {
		return fmt.Errorf("%s: o temporário mudou antes de ser instalado; o destino ficou como estava", what)
	}
	return nil
}
