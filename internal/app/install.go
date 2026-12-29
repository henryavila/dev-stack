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
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/plan"
	"github.com/henryavila/dev-stack/internal/resolve"
	"github.com/henryavila/dev-stack/internal/state"
)

// planID é o ID do item do plano. O detail dele é o único com mais de uma
// linha, e quem as quebra é este pacote: o texto de fora entra por printable.
const planID = "plan"

// installer é uma execução do install, com a trava tomada.
type installer struct {
	d       Deps
	session *state.Session
	emit    func(domain.Event)
	changed bool // alguma ação foi aplicada
}

// Install leva o host ao que todos os projetos registrados pedem, pelo laço do
// ADR 0026, item 7. Só solta a trava depois que a última ação voltou.
func Install(ctx context.Context, d Deps, emit func(domain.Event)) {
	id := string(domain.CommandInstall)
	session, err := d.Store.Lock(ctx, domain.CommandInstall)
	if err != nil {
		emitItem(emit, stateFailure(id, err))
		return
	}
	in := &installer{d: d, session: session, emit: emit}
	want, ok := in.desired()
	if ok && refresh(ctx, in.d, domain.CommandInstall, want, emit) && in.preview(ctx, want) && in.converge(ctx, want) && in.confirm(ctx, want) {
		if err := session.Finish(); err != nil {
			emitItem(emit, domain.Item{ID: id, State: domain.ItemUnverified,
				Detail: fmt.Sprintf("tudo foi aplicado, mas o journal não foi encerrado: %v", err)})
		}
	}
	if err := session.Close(); err != nil {
		emitItem(emit, domain.Item{ID: id, State: domain.ItemUnverified,
			Detail: fmt.Sprintf("a trava não foi solta: %v", err)})
	}
}

// desired une os pedidos dos projetos registrados, na ordem de aplicar (passo
// 2). Falso: não há o que instalar, ou algum projeto não serve.
func (in *installer) desired() ([]domain.Resource, bool) {
	id := string(domain.CommandInstall)
	projects, err := in.d.Store.Projects()
	if err != nil {
		emitItem(in.emit, stateFailure(id, err))
		return nil, false
	}
	if len(projects) == 0 {
		emitItem(in.emit, domain.Item{ID: id, State: domain.ItemSkip, Detail: "nenhum projeto registrado"})
		return nil, false
	}
	var reqs []domain.Requirement
	seen, ok := map[string]bool{}, true
	for i, p := range projects {
		// Só o primeiro registro de cada ID conta (ADR 0026, item 6).
		// escolha do executor: o primeiro cuja pasta ainda existe.
		if seen[p.ID] || in.gone(p, projects[i+1:]) {
			continue
		}
		seen[p.ID] = true
		asked, good := in.load(p)
		reqs, ok = append(reqs, asked...), ok && good
	}
	if !ok {
		return nil, false
	}
	if len(seen) == 0 {
		emitItem(in.emit, domain.Item{
			ID: id, State: domain.ItemSkip, Detail: "nenhum projeto registrado existe mais",
		})
		return nil, false
	}
	want, conflicts := resolve.Merge(reqs)
	emitConflicts(conflicts, in.emit)
	return plan.Order(want), len(conflicts) == 0
}

// gone avisa que a pasta do projeto não existe mais; ele é pulado, ou vale a
// primeira das seguintes do mesmo id que existe. Qualquer outro erro da pasta é
// do load, que bloqueia.
func (in *installer) gone(p state.Project, later []state.Project) bool {
	if !in.missing(p.Dir) {
		return false
	}
	it := domain.Item{
		ID: "project/" + p.ID, State: domain.ItemWarn, Label: p.ID + " em " + p.Dir,
		Detail: "a pasta " + p.Dir + " não existe mais; o projeto foi pulado",
		Hint:   "se o disco não está montado, devolva a pasta a esse caminho; se o projeto mudou de pasta, rode devstack project add na pasta nova",
	}
	next := slices.IndexFunc(later, func(o state.Project) bool { return o.ID == p.ID && !in.missing(o.Dir) })
	if next >= 0 {
		it.Detail = "a pasta " + p.Dir + " não existe mais; vale a pasta " + later[next].Dir
	}
	emitItem(in.emit, it)
	return true
}

func (in *installer) missing(dir string) bool {
	_, err := in.d.FS.Stat(dir)
	return errors.Is(err, fs.ErrNotExist)
}

// load lê um projeto registrado. Os itens dizem de qual projeto são.
func (in *installer) load(p state.Project) ([]domain.Requirement, bool) {
	emit := func(e domain.Event) {
		e.Item.Label = p.ID + " em " + p.Dir + ": " + e.Item.ID
		e.Item.ID = "project/" + p.ID + "/" + e.Item.ID
		in.emit(e)
	}
	got, ok := loadProject(in.d.ReadDeps, CheckInput{Dir: p.Dir}, emit)
	// escolha do executor: o ID do arquivo mudou depois do registro, e outro
	// projeto pode já ter o novo. É recusa, não adivinhação.
	if ok && got.ID != p.ID {
		emitItem(emit, domain.Item{
			ID: validateID(mainFile()), State: domain.ItemFail,
			Detail: fmt.Sprintf("o project.id é %s e o registrado é %s", got.ID, p.ID),
			Hint:   "rode devstack project add na pasta do projeto",
		})
		return nil, false
	}
	return got.Requirements, ok
}

// refresh atualiza o clone de cada cofre pedido, uma vez por repositório e antes
// de observar. Falso: algum não tem clone nenhum, e nada é aplicado; qualquer
// outra falha só avisa, porque vale o clone que há (ADR 0031, item 5).
func refresh(
	ctx context.Context, d Deps, c domain.Command, want []domain.Resource, emit func(domain.Event),
) bool {
	var repos []string
	for _, r := range want {
		if r.Kind == domain.KindVaultItem && !slices.Contains(repos, r.Spec["repo"]) {
			repos = append(repos, r.Spec["repo"])
		}
	}
	ok := true
	for _, repo := range repos {
		err := d.Vault.Refresh(ctx, repo)
		if err == nil {
			continue
		}
		it := domain.Item{ID: "vault/" + repo, State: domain.ItemWarn, Detail: err.Error()}
		switch {
		case ctx.Err() != nil:
			it.State, ok = domain.ItemUnverified, false
		case errors.Is(err, fs.ErrNotExist):
			it.State, ok = domain.ItemFail, false
		case errors.Is(err, domain.ErrNeedsUser):
			it.State, it.Hint = domain.ItemAction, "faça o que falta e rode devstack "+string(c)+" de novo"
		}
		emitItem(emit, it)
	}
	return ok
}

// preview observa tudo e mostra o plano antes de qualquer mudança (passo 3).
// Falso: algum recurso não pôde ser observado, e nada é aplicado.
func (in *installer) preview(ctx context.Context, want []domain.Resource) bool {
	got := make(map[domain.Ref]domain.State, len(want))
	failed := map[domain.Ref]error{}
	var first domain.Ref
	for _, r := range want {
		ref := r.Ref()
		seen, err := observe(ctx, in.d.ReadDeps, r)
		if _, ok := in.d.Appliers[r.Kind]; !ok && err == nil {
			err = noProvider(r.Kind)
		}
		if err != nil {
			if len(failed) == 0 {
				first = ref
			}
			failed[ref] = err
		}
		got[ref] = seen
	}
	if len(failed) > 0 {
		for _, r := range want {
			it := skipped(r, first)
			if err := failed[r.Ref()]; err != nil {
				it.State, it.Detail = domain.ItemUnverified, err.Error()
			}
			emitItem(in.emit, it)
		}
		return false
	}
	p, err := plan.Build(want, got)
	if err != nil {
		emitItem(in.emit, stateFailure(string(domain.CommandInstall), err))
		return false
	}
	emitItem(in.emit, planItem(p, got))
	return true
}

// planItem é o item do plano: uma linha por ação e a contagem por efeito.
func planItem(p domain.Plan, got map[domain.Ref]domain.State) domain.Item {
	count := map[domain.Effect]int{}
	lines := make([]string, 0, len(p.Actions))
	for _, a := range p.Actions {
		ref := a.Resource.Ref()
		count[a.Effect]++
		lines = append(lines, string(a.Effect)+" "+printable(ref.String())+": "+difference(a.Resource, got[ref]))
	}
	if len(lines) == 0 {
		lines = append(lines, "nada a fazer")
	}
	data := map[string]string{}
	for _, e := range effectsOf(domain.CommandInstall) {
		if e != domain.EffectRead {
			data[string(e)] = strconv.Itoa(count[e])
		}
	}
	return domain.Item{
		ID: planID, State: domain.ItemOK, Label: "plano", Detail: strings.Join(lines, "\n"), Data: data,
	}
}

func skipped(r domain.Resource, stop domain.Ref) domain.Item {
	return domain.Item{ID: r.Ref().String(), State: domain.ItemSkip, Detail: "não aplicado: parou em " + stop.String()}
}

// converge leva um recurso por vez ao pedido e para no primeiro que não ficou
// ok; os que sobram saem skip (passos 4 a 6).
func (in *installer) converge(ctx context.Context, want []domain.Resource) bool {
	for i, r := range want {
		it := in.settle(ctx, r)
		emitItem(in.emit, it)
		if it.State == domain.ItemOK || it.State == domain.ItemWarn {
			continue
		}
		for _, left := range want[i+1:] {
			emitItem(in.emit, skipped(left, r.Ref()))
		}
		return false
	}
	return true
}

// confirm observa todos de novo quando algo mudou: aplicar um recurso pode
// desfazer outro que já saiu ok (ADR 0010). Falso: a operação não terminou.
func (in *installer) confirm(ctx context.Context, want []domain.Resource) bool {
	if !in.changed {
		return true
	}
	ok := true
	for _, r := range want {
		it := checkResource(ctx, in.d.ReadDeps, r)
		// O aviso não reprova: ou já saiu no laço, ou não é falha.
		if it.State == domain.ItemOK || it.State == domain.ItemWarn {
			continue
		}
		ok, it.ID = false, "confere/"+it.ID
		if it.State == domain.ItemFail {
			it.Detail = "estava certo e deixou de estar depois das outras ações: " + it.Detail
		}
		emitItem(in.emit, it)
	}
	return ok
}

// settle observa o recurso e decide: adotar o que já está como o pedido, ou
// aplicar (passo 4).
func (in *installer) settle(ctx context.Context, r domain.Resource) domain.Item {
	it := domain.Item{ID: r.Ref().String(), State: domain.ItemUnverified}
	got, err := observe(ctx, in.d.ReadDeps, r)
	if err != nil {
		it.Detail = err.Error()
		return it
	}
	a, needed := plan.For(r, got)
	if needed {
		return in.apply(ctx, a)
	}
	if err := in.session.Adopt(r); err != nil {
		it.Detail = fmt.Sprintf("está como o pedido, mas o estado não foi gravado: %v", err)
		return it
	}
	it.State, it.Data = domain.ItemOK, map[string]string{"changed": "false"}
	return noted(it, got)
}

// apply roda uma ação entre o Begin e o Done e só diz ok depois de observar de
// novo (passo 5).
func (in *installer) apply(ctx context.Context, a domain.Action) domain.Item {
	it := domain.Item{ID: a.Resource.Ref().String(), State: domain.ItemUnverified}
	if err := allow(domain.CommandInstall, a); err != nil {
		it.State, it.Detail = domain.ItemFail, err.Error()
		return it
	}
	id, err := in.session.Begin(a)
	if err != nil {
		it.Detail = fmt.Sprintf("nada foi aplicado: o estado não foi gravado: %v", err)
		return it
	}
	in.changed = true
	given := domain.Action{Effect: a.Effect, Resource: private(a.Resource)}
	applyErr := in.d.Appliers[a.Resource.Kind].Apply(ctx, given)
	doneErr := in.session.Done(id, applyErr)
	if applyErr != nil {
		return applyFailure(it, ctx.Err() != nil, a, applyErr, doneErr)
	}
	if doneErr != nil {
		it.Detail = fmt.Sprintf("aplicado, mas o estado não foi gravado: %v", doneErr)
		return it
	}
	got, err := observe(ctx, in.d.ReadDeps, a.Resource)
	if err != nil {
		it.Detail = fmt.Sprintf("aplicado, mas não conferido: %v", err)
		return it
	}
	if _, needed := plan.For(a.Resource, got); needed {
		it.State = domain.ItemFail
		it.Detail = "aplicado, mas o host não ficou como o pedido: " + difference(a.Resource, got)
		return it
	}
	it.State, it.Detail = domain.ItemOK, "aplicado: "+string(a.Effect)
	it.Data = map[string]string{"changed": "true"}
	return noted(it, got)
}

// applyFailure completa o item da ação que falhou. Interrompida, não se sabe o
// que ela fez: continua "não verificado".
func applyFailure(it domain.Item, interrupted bool, a domain.Action, applyErr, doneErr error) domain.Item {
	it.Detail = fmt.Sprintf("%s falhou: %v", a.Effect, applyErr)
	switch {
	case interrupted:
		it.Detail = fmt.Sprintf("%s interrompido: %v", a.Effect, applyErr)
	case errors.Is(applyErr, host.ErrNoRoot):
		it.State, it.Hint = domain.ItemAction, "rode sudo -v e repita"
	case errors.Is(applyErr, domain.ErrNeedsUser):
		it.State, it.Hint = domain.ItemAction, "faça o que falta e rode devstack install de novo"
		// No cofre, o que só a pessoa dá é a identidade (ADR 0031, item 5).
		if a.Resource.Kind == domain.KindVaultItem {
			it.Hint = "rode devstack identity import <arquivo> e depois devstack install"
		}
	default:
		it.State = domain.ItemFail
	}
	if doneErr != nil {
		it.State = domain.ItemUnverified
		it.Detail += fmt.Sprintf("; o estado não foi gravado: %v", doneErr)
	}
	return it
}
