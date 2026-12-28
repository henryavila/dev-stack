package linux

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

// writeRoot grava data em dest, com o modo pedido e de root:root. A pasta de
// dest é do sistema; a que falta nasce 0755 de root. Numa falha, dest fica como
// estava.
//
// O temporário mora na pasta da pessoa, e outro processo dela pode trocá-lo até
// o install o ler. Por isso o install não escreve em dest: ele copia para um
// arquivo de root ao lado, o conteúdo dessa cópia é conferido, e só então ela
// ganha o modo e, por rename, o lugar.
//
// data pode ser uma chave: não vai a argv nem a erro (ADR 0004).
func (p *platform) writeRoot(ctx context.Context, dest string, data []byte, mode fs.FileMode) (err error) {
	if !path.IsAbs(dest) || path.Clean(dest) != dest || dest == "/" {
		return fmt.Errorf("gravar como root: destino inválido: %q", dest)
	}
	if mode&^fs.ModePerm != 0 {
		return fmt.Errorf("gravar %s: modo inválido: %v", dest, mode)
	}
	dir := path.Join(p.data, "tmp")
	if err := p.fs.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("gravar %s: %w", dest, err)
	}
	// O nome é fixo por destino: a sobra de um processo morto é regravada e
	// apagada na próxima vez.
	tmp := path.Join(dir, "root"+strings.ReplaceAll(dest, "/", "_"))
	defer func() {
		if rmErr := p.fs.Remove(tmp); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("apagar o temporário: %w", rmErr))
		}
	}()
	if err := p.fs.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("gravar %s: %w", dest, err)
	}
	return p.placeRoot(ctx, tmp, dest, data, mode)
}

// placeRoot leva tmp a dest, pela cópia de root. O ponto no nome dela a tira
// das pastas que o nginx e o update-ca-certificates leem por glob.
func (p *platform) placeRoot(ctx context.Context, tmp, dest string, data []byte, mode fs.FileMode) error {
	what := "gravar " + dest
	staged := path.Join(path.Dir(dest), "."+path.Base(dest)+".devstack-new")
	_, err := p.run(ctx, what, root(fileLimit,
		"install", "-D", "-m", "0600", "-o", "root", "-g", "root", "--", tmp, staged))
	if errors.Is(err, host.ErrNoRoot) {
		return err // nada rodou: não há cópia para apagar
	}
	if err == nil {
		err = p.replaceRoot(ctx, what, staged, dest, sha256.Sum256(data), mode)
	}
	if err == nil {
		return nil
	}
	// A limpeza roda também quando a falha é o cancelamento.
	_, rmErr := p.run(context.WithoutCancel(ctx), "apagar "+staged, root(fileLimit, "rm", "-f", "--", staged))
	return errors.Join(err, rmErr)
}

// replaceRoot confere a cópia de root e a põe no lugar de dest.
func (p *platform) replaceRoot(ctx context.Context, what, staged, dest string, want [sha256.Size]byte, mode fs.FileMode) error {
	out, err := p.run(ctx, what, root(fileLimit, "sha256sum", "--", staged))
	if err != nil {
		return err
	}
	if got, _, _ := strings.Cut(out, " "); got != hex.EncodeToString(want[:]) {
		return fmt.Errorf("%s: o temporário mudou antes de ser instalado; o destino ficou como estava", what)
	}
	if _, err := p.run(ctx, what, root(fileLimit, "chmod", fmt.Sprintf("%04o", mode), "--", staged)); err != nil {
		return err
	}
	_, err = p.run(ctx, what, root(fileLimit, "mv", "-fT", "--", staged, dest))
	return err
}
