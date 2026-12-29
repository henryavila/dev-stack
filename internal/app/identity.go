package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
)

// maxPassphrase é o teto do arquivo de senha, o mesmo da resposta no terminal.
const maxPassphrase = 4096

// IdentityNew cria a identidade do cofre e grava em out a cópia cifrada. A senha
// vem de passFile ou, sem ele, do terminal, duas vezes (ADR 0031, item 4).
func IdentityNew(ctx context.Context, d Deps, out, passFile string, emit func(domain.Event)) {
	id := domain.CommandIdentityNew
	// Antes de pedir a senha à toa; quem garante a recusa é o provider.
	if _, err := d.Identity.Show(ctx); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			err = errors.New("já há uma identidade nesta máquina, e o devstack não a troca")
		}
		emitItem(emit, identityItem(id, "", "", err))
		return
	}
	pass, stop := passphrases(ctx, d, id, passFile, "Senha da cópia da identidade", "Repita a senha")
	if stop != nil {
		emitItem(emit, *stop)
		return
	}
	emitItem(emit, locked(ctx, d, id, func() domain.Item {
		public, err := d.Identity.New(ctx, out, pass[0], pass[1])
		return identityItem(id, public, public, err)
	}))
}

// IdentityImport grava nesta máquina a identidade do arquivo cifrado.
func IdentityImport(ctx context.Context, d Deps, file, passFile string, emit func(domain.Event)) {
	id := domain.CommandIdentityImport
	pass, stop := passphrases(ctx, d, id, passFile, "Senha do arquivo da identidade")
	if stop != nil {
		emitItem(emit, *stop)
		return
	}
	emitItem(emit, locked(ctx, d, id, func() domain.Item {
		public, err := d.Identity.Import(ctx, file, pass[0])
		return identityItem(id, public, "impressão "+fingerprint(public), err)
	}))
}

// IdentityShow diz a chave pública da identidade desta máquina.
func IdentityShow(ctx context.Context, d Deps, emit func(domain.Event)) {
	public, err := d.Identity.Show(ctx)
	it := identityItem(domain.CommandIdentityShow, public, public, err)
	if errors.Is(err, fs.ErrNotExist) {
		it.State, it.Hint = domain.ItemAction, "rode devstack identity import <arquivo> ou devstack identity new --out <arquivo>"
	}
	emitItem(emit, it)
}

// passphrases devolve uma senha por pergunta; com o arquivo, a mesma em todas.
// O item é o que impediu de ter a senha.
func passphrases(
	ctx context.Context, d Deps, c domain.Command, file string, labels ...string,
) ([]domain.Secret, *domain.Item) {
	if file != "" {
		pass, err := passphraseFile(d, file)
		if err != nil {
			it := identityItem(c, "", "", err)
			return nil, &it
		}
		return slices.Repeat([]domain.Secret{pass}, len(labels)), nil
	}
	if !d.Prompt.Interactive() {
		return nil, &domain.Item{ID: string(c), State: domain.ItemAction, Detail: "sem terminal para pedir a senha",
			Hint: "use --passphrase-file <arquivo com permissão 0600>"}
	}
	var out []domain.Secret
	for _, label := range labels {
		pass, err := d.Prompt.Secret(ctx, label)
		if err != nil {
			return nil, &domain.Item{ID: string(c), State: domain.ItemUnverified, Detail: err.Error()}
		}
		out = append(out, pass)
	}
	return out, nil
}

// privateFile lê um arquivo comum 0600, sem seguir link.
func privateFile(d Deps, path string, limit int64) ([]byte, error) {
	info, err := d.FS.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode() != 0o600 || info.Size() > limit {
		return nil, fmt.Errorf("%q tem de ser um arquivo comum de até %d bytes, sem link, com permissão 0600: rode chmod 600", path, limit)
	}
	return d.FS.ReadFile(path)
}

// passphraseFile lê a senha de um arquivo comum 0600, sem seguir link, e tira
// uma quebra de linha do fim.
func passphraseFile(d Deps, path string) (domain.Secret, error) {
	raw, err := privateFile(d, path, maxPassphrase)
	if err != nil {
		return domain.Secret{}, err
	}
	defer clear(raw)
	// escolha do executor: o CRLF conta como uma quebra de linha.
	line, ended := strings.CutSuffix(string(raw), "\n")
	if ended {
		line = strings.TrimSuffix(line, "\r")
	}
	if line == "" {
		return domain.Secret{}, fmt.Errorf("o arquivo de senha %q está vazio: escreva a senha nele", path)
	}
	return domain.NewSecret([]byte(line)), nil
}

// locked roda o que grava com a trava global: dois devstack não criam duas
// identidades.
func locked(ctx context.Context, d Deps, c domain.Command, run func() domain.Item) domain.Item {
	session, err := d.Store.Lock(ctx, c)
	if err != nil {
		return stateFailure(string(c), err)
	}
	it := run()
	if err := session.Close(); err != nil {
		it.State, it.Detail = domain.ItemUnverified, fmt.Sprintf("a trava não foi solta: %v", err)
	}
	return it
}

// identityItem é o item dos comandos identity. A chave inteira vai no JSON;
// detail é o que o texto mostra quando deu certo.
func identityItem(c domain.Command, public, detail string, err error) domain.Item {
	it := domain.Item{ID: string(c), State: domain.ItemFail}
	var unread *fs.PathError
	switch {
	case err == nil:
		it.State, it.Label, it.Detail = domain.ItemOK, "chave pública", detail
		it.Data = map[string]string{"public": public}
		return it
	case errors.As(err, &unread), errors.Is(err, context.Canceled):
		it.State = domain.ItemUnverified
	}
	it.Detail = err.Error()
	return it
}

// fingerprint é o SHA-256 da chave pública, curto e em grupos, para uma pessoa
// conferir: a chave tem quase 2.000 caracteres.
func fingerprint(public string) string {
	sum := sha256.Sum256([]byte(public))
	text := hex.EncodeToString(sum[:16])
	groups := make([]string, 0, len(text)/4)
	for i := 0; i < len(text); i += 4 {
		groups = append(groups, text[i:i+4])
	}
	return strings.Join(groups, "-")
}
