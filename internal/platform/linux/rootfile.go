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
func (p *platform) writeRoot(ctx context.Context, dest string, data []byte, mode fs.FileMode) (err error) {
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
	dir := path.Join(p.data, "tmp")
	if err := p.fs.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	// O nome é fixo por destino: a sobra de um processo morto é regravada e
	// apagada na próxima vez.
	tmp := path.Join(dir, stageName(dest))
	defer func() {
		if rmErr := p.fs.Remove(tmp); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("apagar o temporário: %w", rmErr))
		}
	}()
	if err := p.fs.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return p.placeRoot(ctx, what, tmp, dest, sha256.Sum256(data), mode)
}

// stageName dá o nome da cópia de dest: único por destino e de tamanho fixo,
// porque o caminho inteiro num nome só pode passar do limite de 255 bytes.
func stageName(dest string) string {
	sum := sha256.Sum256([]byte(dest))
	return "root-" + hex.EncodeToString(sum[:16])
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
	// O stat não segue link.
	out, err := p.run(ctx, what, root(fileLimit, "stat", "-c", "%F:%a:%u", "--", parent, newDir))
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		return fmt.Errorf("%s: saída inesperada do stat: %q", what, clean(out))
	}
	if perm, ok := rootDir(lines[0]); !ok || perm&0o022 != 0 {
		return fmt.Errorf("%s: %s tem de ser uma pasta de root, sem escrita para grupo ou outros, e é %q: "+
			"rode sudo chown root:root %s e sudo chmod go-w %s, ou apague-a se não for uma pasta, e repita",
			what, parent, clean(lines[0]), parent, parent)
	}
	if perm, ok := rootDir(lines[1]); !ok || perm != 0o700 {
		return fmt.Errorf("%s: %s tem de ser uma pasta de root com modo 0700, e é %q: rode sudo rm -rf %s e repita",
			what, newDir, clean(lines[1]), newDir)
	}
	return nil
}

// rootDir lê uma linha tipo:modo:uid do stat. ok é ser pasta de verdade e de
// root. O setgid, que a pasta herda da de cima, não entra em perm.
func rootDir(line string) (perm fs.FileMode, ok bool) {
	parts := strings.Split(line, ":")
	if len(parts) != 3 || parts[0] != "directory" || parts[2] != "0" {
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

// placeRoot leva tmp a dest pela cópia em newDir.
func (p *platform) placeRoot(ctx context.Context, what, tmp, dest string, want [sha256.Size]byte, mode fs.FileMode) error {
	staged := path.Join(newDir, path.Base(tmp))
	_, err := p.run(ctx, what, root(fileLimit,
		"install", "-m", octal(mode), "-o", "root", "-g", "root", "--", tmp, staged))
	if errors.Is(err, host.ErrNoRoot) {
		return err // nada rodou: não há cópia para apagar
	}
	if err == nil {
		err = p.replaceRoot(ctx, what, staged, dest, want)
	}
	if err == nil {
		return nil
	}
	// A limpeza roda também quando a falha é o cancelamento.
	_, rmErr := p.run(context.WithoutCancel(ctx), "apagar "+staged, root(fileLimit, "rm", "-f", "--", staged))
	return errors.Join(err, rmErr)
}

// replaceRoot confere a cópia de root e a põe no lugar de dest, por rename.
func (p *platform) replaceRoot(ctx context.Context, what, staged, dest string, want [sha256.Size]byte) error {
	out, err := p.run(ctx, what, root(fileLimit, "sha256sum", "--", staged))
	if err != nil {
		return err
	}
	if got, _, _ := strings.Cut(strings.TrimSpace(out), " "); got != hex.EncodeToString(want[:]) {
		return fmt.Errorf("%s: o temporário mudou antes de ser instalado; o destino ficou como estava", what)
	}
	_, err = p.run(ctx, what, root(fileLimit, "mv", "-fT", "--", staged, dest))
	return err
}
