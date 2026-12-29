package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
)

// maxIdentity: o arquivo do identity new tem menos de 1 KiB.
const maxIdentity = 64 << 10

// VaultPeople é o pedido dos verbos que mudam a lista de pessoas. Identity é o arquivo de
// outra identidade, a de recuperação, e PassFile o da senha dele.
type VaultPeople struct {
	VaultSave
	Name, Key, Identity, PassFile string
}

// VaultRecipients mostra a lista de pessoas do clone que há. A chave inteira só vai no JSON.
func VaultRecipients(ctx context.Context, d Deps, dir string, emit func(domain.Event)) {
	c := domain.CommandVaultRecipientsList
	repo, ok := repoOf(d, c, dir, emit)
	if !ok {
		return
	}
	list, err := d.Vault.Recipients(ctx, repo)
	if err != nil {
		it := vaultFailure(ctx, string(c), err)
		if errors.Is(err, fs.ErrNotExist) {
			it = domain.Item{ID: string(c), State: domain.ItemUnverified, Detail: "cofre não clonado", Hint: "rode devstack vault apply, que o clona"}
		}
		emitItem(emit, it)
		return
	}
	for _, r := range list {
		it := domain.Item{ID: "recipient/" + r.Name, State: domain.ItemOK, Detail: "impressão " + fingerprint(r.Key),
			Data: map[string]string{"key": r.Key, "fingerprint": fingerprint(r.Key), "recovery": strconv.FormatBool(r.Recovery)}}
		if r.Recovery {
			it.Detail += ", chave de recuperação"
		}
		emitItem(emit, it)
	}
}

// VaultSetRecipients é o add, o remove e o replace, conforme c: calcula a lista inteira e
// recifra o cofre para ela.
func VaultSetRecipients(ctx context.Context, d Deps, c domain.Command, in VaultPeople, emit func(domain.Event)) {
	repo, ok := repoOf(d, c, in.Dir, emit)
	if !ok || !answerable(d, c, in.VaultSave, emit) {
		return
	}
	var identity, pass domain.Secret
	if in.Identity != "" {
		raw, err := privateFile(d, in.Identity, maxIdentity)
		if err != nil {
			emitItem(emit, identityItem(c, "", "", err))
			return
		}
		got, stop := passphrases(ctx, d, c, in.PassFile, "Senha do arquivo da identidade")
		if stop != nil {
			emitItem(emit, *stop)
			return
		}
		identity, pass = domain.NewSecret(raw), got[0]
	}
	emitItem(emit, locked(ctx, d, c, func() domain.Item {
		if err := d.Vault.Refresh(ctx, repo); err != nil {
			return vaultFailure(ctx, string(c), err)
		}
		was, err := d.Vault.Recipients(ctx, repo)
		if err != nil {
			return vaultFailure(ctx, string(c), err)
		}
		want, what, err := newList(c, in, was)
		if err != nil {
			return vaultFailure(ctx, string(c), err)
		}
		if stop := confirmed(ctx, d, c, in.VaultSave, what+". Recifrar o cofre "+repo+" inteiro e fazer o commit?"); stop != nil {
			return *stop
		}
		owed, err := d.Vault.SetRecipients(ctx, repo, want, identity, pass)
		if err != nil {
			return vaultFailure(ctx, string(c), err)
		}
		for _, p := range owed {
			emitItem(emit, domain.Item{ID: "rotation/" + p.ID, State: domain.ItemWarn, Detail: printable(p.Member) + " podia ler esta chave",
				Hint: "se é segredo, troque o valor no provedor e no cofre; depois, rode devstack vault rotated"})
		}
		return told(c, send(ctx, d, string(c), in.VaultSave, repo, "cofre: muda a lista de pessoas"))
	}))
}

// told põe no item o que recifrar não resolve.
// escolha do executor: o replace não cria rotação, só avisa. A pessoa segue na lista, e na
// maioria das vezes trocou de máquina.
func told(c domain.Command, it domain.Item) domain.Item {
	const history = "quem tem a chave antiga ainda lê o que está no histórico do git: "
	more := map[domain.Command]string{
		domain.CommandVaultRecipientsRemove:  history + "troque os segredos listados e marque cada um com devstack vault rotated <id>",
		domain.CommandVaultRecipientsReplace: history + "se ela vazou, troque também os segredos do cofre",
	}[c]
	it.Hint = strings.TrimPrefix(it.Hint+"; "+more, "; ")
	it.Hint = strings.TrimSuffix(it.Hint, "; ")
	return it
}

// newList é a lista que o verbo pede, e a mudança em texto, com a impressão da chave.
func newList(c domain.Command, in VaultPeople, was []provider.Recipient) ([]provider.Recipient, string, error) {
	want := slices.Clone(was)
	who := printable(in.Name)
	if c == domain.CommandVaultRecipientsAdd {
		return append(want, provider.Recipient{Name: in.Name, Key: in.Key}),
			fmt.Sprintf("Entra %s, chave de impressão %s, que vai poder ler todo o cofre", who, fingerprint(in.Key)), nil
	}
	i := slices.IndexFunc(was, func(r provider.Recipient) bool { return r.Name == in.Name })
	switch {
	case i < 0:
		return nil, "", fmt.Errorf("a lista do cofre não tem %q: rode devstack vault recipients list", in.Name)
	case c == domain.CommandVaultRecipientsReplace:
		want[i].Key = in.Key
		return want, fmt.Sprintf("A chave de %s, de impressão %s, dá lugar à de impressão %s", who, fingerprint(was[i].Key), fingerprint(in.Key)), nil
	case was[i].Recovery:
		return nil, "", fmt.Errorf("%q é a única chave de recuperação, e o cofre não fica sem uma: troque-a com devstack vault recipients replace", in.Name)
	}
	return slices.Delete(want, i, i+1), fmt.Sprintf("Sai %s, chave de impressão %s", who, fingerprint(was[i].Key)), nil
}

// VaultRotated marca como feitas as rotações de ids.
func VaultRotated(ctx context.Context, d Deps, in VaultSave, ids []string, emit func(domain.Event)) {
	c := domain.CommandVaultRotated
	repo, ok := repoOf(d, c, in.Dir, emit)
	if !ok || !answerable(d, c, in, emit) {
		return
	}
	emitItem(emit, locked(ctx, d, c, func() domain.Item {
		if err := d.Vault.Refresh(ctx, repo); err != nil {
			return vaultFailure(ctx, string(c), err)
		}
		names := make([]string, len(ids))
		for i, id := range ids {
			names[i] = printable(id)
		}
		what := "Já trocados no provedor: " + strings.Join(names, ", ")
		if stop := confirmed(ctx, d, c, in, what+". Marcar e fazer o commit no cofre "+repo+"?"); stop != nil {
			return *stop
		}
		if err := d.Vault.Rotated(ctx, repo, ids); err != nil {
			return vaultFailure(ctx, string(c), err)
		}
		return send(ctx, d, string(c), in, repo, "cofre: marca rotações")
	}))
}

// repoOf é o cofre do projeto da pasta, com ou sem itens. Falso: não há, e o item já saiu.
func repoOf(d Deps, c domain.Command, dir string, emit func(domain.Event)) (string, bool) {
	p, ok := loadProject(d.ReadDeps, CheckInput{Dir: dir}, emit)
	if ok && p.Vault.Repo == "" {
		emitItem(emit, domain.Item{ID: string(c), State: domain.ItemFail, Detail: "o projeto não tem cofre",
			Hint: "rode na pasta de um projeto com [vault] no devstack.toml, ou use --project"})
	}
	return p.Vault.Repo, ok && p.Vault.Repo != ""
}

// answerable é falso quando não há quem responda se pode gravar.
func answerable(d Deps, c domain.Command, in VaultSave, emit func(domain.Event)) bool {
	if in.Commit || d.Prompt.Interactive() {
		return true
	}
	emitItem(emit, domain.Item{ID: string(c), State: domain.ItemAction, Detail: "sem terminal para perguntar, e nada foi gravado no cofre",
		Hint: "use --commit e --push"})
	return false
}

// confirmed pergunta antes de gravar; o item é o que impediu.
func confirmed(ctx context.Context, d Deps, c domain.Command, in VaultSave, question string) *domain.Item {
	yes, err := agreed(ctx, d, in.Commit, question)
	if err != nil {
		it := vaultFailure(ctx, string(c), err)
		return &it
	}
	if !yes {
		return &domain.Item{ID: string(c), State: domain.ItemAction, Detail: "não foi confirmado, e nada foi gravado no cofre"}
	}
	return nil
}
