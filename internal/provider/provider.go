// Package provider guarda a interface de um provider de recurso: o que ele
// descreve sem portas, o que observa e o que aplica (ADR 0001; ADR 0023).
// Recebe as portas do host pelos construtores de cada provider (ADR 0002).
package provider

import (
	"context"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Descriptor é o que se sabe de um provider sem portas.
type Descriptor struct {
	Kind         domain.ResourceKind  // ADR 0001
	Removal      domain.Removal       // ADR 0010, regra 6
	Observations []domain.Observation // D05-36
}

// Observer observa um tipo de recurso. É tudo o que check e prod recebem
// (ADR 0003, itens 5 e 6): sem Apply, o ReadOnlyExecutor não aplica por tipo.
type Observer interface {
	Observe(ctx context.Context, r domain.Resource) (domain.State, error)
}

// Applier aplica ações a um tipo de recurso. Só o executor o chama (ADR 0003, item 2).
type Applier interface {
	Apply(ctx context.Context, a domain.Action) error
}

// VaultRef é o cofre de um projeto e os itens que ele declara. No Capture, Dir
// vazio parte do que o cofre tem, sem olhar os destinos: é o vault edit.
type VaultRef struct {
	Project, Dir, Repo, Scope string
	Items                     []domain.Resource
}

// VaultDiff é uma chave que difere entre duas versões de um item do cofre
// (ADR 0031, item 7). Nunca leva valor. Change é "nova", "mudou", "saiu", OnlyHere ou Behind.
type VaultDiff struct{ Item, Key, Change string }

// OnlyHere é a chave que fica como está: só o destino a tem, com o valor que o cofre
// deixou de ter. Não muda o cofre.
const OnlyHere = "só aqui, retirada do cofre"

// Behind é a chave em que vale o que o cofre tem, e o destino está diferente. Também não
// muda o cofre.
const Behind = "diferente daqui, e vale o do cofre"

// Vault são as operações do cofre que não são de um recurso só (ADR 0031, item
// 7). Os outros métodos do ADR entram com os verbos que os usam.
type Vault interface {
	// Capture junta os destinos num rascunho e diz o que muda no cofre.
	Capture(ctx context.Context, v VaultRef) (Draft, []VaultDiff, error)
	// Apply grava os destinos do item, ou de todos com item vazio. A diferença é o
	// que a pessoa editou: sem force, ficou como estava; com ele, foi trocado,
	// depois de copiado.
	Apply(ctx context.Context, v VaultRef, item string, force bool) ([]VaultDiff, error)
	// Status só lê: o que a pessoa editou nos destinos dos itens ou, sem item nenhum,
	// as rotações por fazer do repositório.
	Status(ctx context.Context, v VaultRef) ([]VaultDiff, []Pending, error)
	// Ready recusa o clone com algo por gravar ou por enviar, e diz como resolver.
	Ready(ctx context.Context, repo string) error
	// Recipients é a lista de pessoas do clone que há; sem clone, fs.ErrNotExist. sent
	// falso é que o remoto não tem essa lista.
	Recipients(ctx context.Context, repo string) (list []Recipient, sent bool, err error)
	// Proposals são os outros ramos do remoto com arquivos do cofre. Depois de recifrar, eles
	// ainda estão na lista velha.
	Proposals(ctx context.Context, repo string) ([]string, error)
	// SetRecipients troca a lista por want e recifra todos os escopos, ou nada. identity é
	// o arquivo do Identity.New, que pass abre; vazia, é a desta máquina. Devolve as chaves
	// que quem saiu podia ler.
	// escolha do executor: o pass entrou porque só o provider/vault abre aquele arquivo.
	SetRecipients(ctx context.Context, repo string, want []Recipient, identity, pass domain.Secret) ([]Pending, error)
	// Rotated marca as rotações de ids. O que termina em barra vale por prefixo; com um
	// que não casa nenhuma, nada é marcado. marked falso é que já estavam todas.
	Rotated(ctx context.Context, repo string, ids []string) (marked bool, err error)
	// Publish faz o commit do que o Seal, o SetRecipients ou o Rotated gravou e, com push, o envia. Sem message
	// não há commit, e o erro, domain.ErrNeedsUser, diz como fazê-lo à mão.
	Publish(ctx context.Context, repo, message string, push bool) error
	// Refresh clona o repositório ou faz pull --ff-only. O erro diz o que há:
	// com fs.ErrNotExist, não há clone nenhum; com domain.ErrNeedsUser, o clone
	// e o remoto divergiram; com outro, vale o clone que já existe.
	Refresh(ctx context.Context, repo string) error
}

// Pending é uma chave que Member podia ler quando saiu da lista, e que ainda não
// foi trocada no provedor.
type Pending struct{ ID, Member, Since string }

// Recipient é uma pessoa da lista do cofre, com a chave pública dela.
type Recipient struct {
	Name, Key string
	Recovery  bool
}

// Draft é um rascunho, com os valores em claro numa pasta 0700.
type Draft interface {
	// Edit confirma a lista de pessoas, abre o editor e devolve a diferença contra o
	// cofre.
	Edit(ctx context.Context) ([]VaultDiff, error)
	// Seal cifra e grava no clone, sem commit. Mudança na lista de pessoas, e troca ou
	// retirada de valor que esta máquina não aplicou, só com um sim no terminal.
	Seal(ctx context.Context) error
	// Discard apaga a pasta. Pode ser chamado de novo.
	Discard() error
}

// Identity é a identidade do cofre desta máquina (ADR 0031, item 4). Nenhum
// método devolve a chave privada, só a pública.
type Identity interface {
	// New cria a identidade: grava em out a cópia cifrada e só depois a da
	// máquina. As duas senhas têm de ser iguais.
	New(ctx context.Context, out string, pass, again domain.Secret) (public string, err error)
	// Import abre o arquivo do New e grava a identidade na máquina.
	Import(ctx context.Context, file string, pass domain.Secret) (public string, err error)
	// Show dá a chave pública; sem identidade, o erro é fs.ErrNotExist.
	Show(ctx context.Context) (public string, err error)
}
