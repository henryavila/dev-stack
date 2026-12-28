package vault

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
)

// maxLocked: uma identidade cifrada tem menos de 1 KiB.
const maxLocked = 64 << 10

// restore é a saída de quem tem um identity.txt estragado, sem perdê-lo.
const restore = "para repor da cópia, guarde esse arquivo noutro lugar, tirando-o daí, e rode devstack identity import <cópia>"

type identity struct {
	fs   host.FS
	file string // a identidade desta máquina, sem senha
}

// NewIdentity guarda a identidade em Data/identity.txt.
func NewIdentity(rw host.Ports) provider.Identity {
	return identity{rw.FS, path.Join(path.Clean(rw.Data), "identity.txt")}
}

// New grava primeiro a cópia cifrada: se cair no meio, não há identidade em uso
// sem cópia. Entre a conferência e a gravação há uma janela, que a trava do
// devstack fecha só contra outro devstack.
func (i identity) New(ctx context.Context, out string, pass, again domain.Secret) (string, error) {
	if subtle.ConstantTimeCompare(pass.Reveal(), again.Reveal()) != 1 {
		return "", errors.New("as duas senhas são diferentes, e nada foi gravado")
	}
	if err := errors.Join(ctx.Err(), i.free()); err != nil {
		return "", err
	}
	if err := i.vacant(out); err != nil {
		return "", err
	}
	secret, public, err := seal.NewIdentity()
	if err != nil {
		return "", err
	}
	sealed, err := seal.LockIdentity(secret, pass)
	if err != nil {
		return "", err
	}
	if err := i.fs.WriteFile(out, sealed, 0o600); err != nil {
		return "", fmt.Errorf("gravar %q: %w", out, err)
	}
	// O out pode ser o próprio identity.txt, escrito por outro caminho.
	if err := i.vacant(i.file); err != nil {
		return "", errors.Join(err, i.fs.Remove(out))
	}
	if err := i.keep(secret); err != nil {
		return "", fmt.Errorf("%w; a cópia cifrada ficou em %q: rode devstack identity import nela", err, out)
	}
	return public, nil
}

func (i identity) Import(ctx context.Context, file string, pass domain.Secret) (string, error) {
	if err := errors.Join(ctx.Err(), i.free()); err != nil {
		return "", err
	}
	// Sem seguir link: só o arquivo comum que ninguém mais lê.
	info, err := i.fs.Lstat(file)
	if err != nil {
		return "", err
	}
	if info.Mode() != 0o600 || info.Size() > maxLocked {
		return "", fmt.Errorf("%q tem de ser um arquivo comum de até %d bytes, sem link, com permissão 0600: rode chmod 600", file, maxLocked)
	}
	sealed, err := i.fs.ReadFile(file)
	if err != nil {
		return "", err
	}
	secret, err := seal.UnlockIdentity(sealed, pass)
	if err != nil {
		return "", err
	}
	public, err := seal.PublicKey(secret)
	if err != nil {
		return "", err
	}
	return public, i.keep(secret)
}

func (i identity) Show(context.Context) (string, error) {
	raw, err := i.fs.ReadFile(i.file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("não há identidade nesta máquina: %w", err)
	}
	if err != nil {
		return "", err
	}
	public, err := seal.PublicKey(domain.NewSecret(raw))
	if err != nil {
		return "", fmt.Errorf("%q está estragado: %w; %s", i.file, err, restore)
	}
	return public, nil
}

// free é o vacant do identity.txt: o que está lá pode estar estragado.
func (i identity) free() error {
	if err := i.vacant(i.file); err != nil {
		return fmt.Errorf("%w; %s", err, restore)
	}
	return nil
}

// vacant é erro quando já há algo em name, um link inclusive.
func (i identity) vacant(name string) error {
	_, err := i.fs.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%q já existe, e o devstack não sobrescreve", name)
}

func (i identity) keep(secret domain.Secret) error {
	if err := i.fs.MkdirAll(path.Dir(i.file), 0o700); err != nil {
		return err
	}
	if err := i.fs.WriteFile(i.file, append(secret.Reveal(), '\n'), 0o600); err != nil {
		return fmt.Errorf("gravar a identidade: %w", err)
	}
	return nil
}
