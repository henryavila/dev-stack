package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/state"
)

// ProjectAdd registra o projeto da pasta dir, absoluta. Valida antes: projeto
// inválido não é registrado.
func ProjectAdd(ctx context.Context, d ReadDeps, dir string, emit func(domain.Event)) {
	p, ok := loadProject(d, CheckInput{Dir: dir}, emit)
	if !ok {
		return
	}
	id := "project/" + p.ID
	common, err := commonDir(ctx, d, dir)
	if err != nil {
		emitItem(emit, domain.Item{ID: id, State: domain.ItemUnverified, Detail: err.Error()})
		return
	}
	entry := state.Project{ID: p.ID, Dir: dir, CommonDir: common}
	kept, err := register(ctx, d.Store, entry)
	if err != nil {
		it := registerFailure(id, err)
		if errors.Is(err, state.ErrProjectID) && movedRepo(d, entry) {
			it.Hint = "se o repositório mudou de lugar, rode git worktree repair nele e registre de novo; " +
				"se o disco dele não está montado, monte-o"
		}
		emitItem(emit, it)
		return
	}
	emitItem(emit, projectItem(kept))
}

// ProjectList emite um item por projeto registrado. Não escreve nada.
func ProjectList(d ReadDeps, emit func(domain.Event)) {
	id := string(domain.CommandProjectList)
	projects, err := d.Store.Projects()
	if err != nil {
		emitItem(emit, domain.Item{ID: id, State: domain.ItemUnverified, Detail: err.Error()})
		return
	}
	// Lista de itens vazia sairia 2 (ADR 0026, item 7).
	if len(projects) == 0 {
		emitItem(emit, domain.Item{ID: id, State: domain.ItemSkip, Detail: "nenhum projeto registrado"})
		return
	}
	for _, p := range projects {
		emitItem(emit, projectItem(p))
	}
}

func projectItem(p state.Project) domain.Item {
	return domain.Item{
		ID: "project/" + p.ID, State: domain.ItemOK, Label: p.ID + " em " + p.Dir,
		Data: map[string]string{"id": p.ID, "dir": p.Dir, "common_dir": p.CommonDir},
	}
}

// register grava o projeto com a trava e devolve o registro da pasta, que pode
// não ser o pedido: repetir a pasta não muda o que havia.
func register(ctx context.Context, store *state.Store, p state.Project) (state.Project, error) {
	session, err := store.Lock(ctx, domain.CommandProjectAdd)
	if err != nil {
		return state.Project{}, err
	}
	var kept state.Project
	if err = session.AddProject(p); err == nil {
		kept, err = registered(store, p.Dir)
	}
	return kept, errors.Join(err, session.Close())
}

func registered(store *state.Store, dir string) (state.Project, error) {
	all, err := store.Projects()
	if err != nil {
		return state.Project{}, err
	}
	i := slices.IndexFunc(all, func(p state.Project) bool { return p.Dir == dir })
	if i < 0 {
		return state.Project{}, fmt.Errorf("o registro de %s não está no estado depois de gravado", dir)
	}
	return all[i], nil
}

// registerFailure separa a recusa, que foi verificada, da falha do estado.
func registerFailure(id string, err error) domain.Item {
	it := stateFailure(id, err)
	if errors.Is(err, state.ErrProjectID) {
		it.State, it.Hint = domain.ItemFail, "troque o project.id de um dos dois projetos"
	}
	return it
}

// movedRepo diz se um registro vivo do mesmo id guarda uma pasta git comum
// que não existe mais. Só escolhe a dica: a recusa já foi feita.
func movedRepo(d ReadDeps, p state.Project) bool {
	all, err := d.Store.Projects()
	missing := func(path string) bool {
		_, err := d.FS.Stat(path)
		return errors.Is(err, fs.ErrNotExist)
	}
	return err == nil && slices.ContainsFunc(all, func(o state.Project) bool {
		return o.ID == p.ID && o.CommonDir != "" && !missing(o.Dir) && missing(o.CommonDir)
	})
}

// stateFailure é o item de um erro do estado. Trava ocupada é uma recusa; o
// dono pode não ser conhecido.
func stateFailure(id string, err error) domain.Item {
	it := domain.Item{ID: id, State: domain.ItemUnverified, Detail: err.Error()}
	var busy *host.BusyError
	if errors.As(err, &busy) {
		it.State, it.Hint = domain.ItemFail, "espere a outra operação terminar e repita"
		it.Detail = "outro devstack está rodando"
		if busy.Holder.Valid() {
			it.Detail += ": comando " + string(busy.Holder)
		}
	}
	return it
}

// commonDir devolve a pasta git comum; "" fora do git. Qualquer outra recusa do
// git é erro: registrar "" sem saber recusaria depois uma worktree.
func commonDir(ctx context.Context, d ReadDeps, dir string) (string, error) {
	argv := append([]string{"git"}, gitCommonDir()...)
	res, err := d.Git.Observe(ctx, host.Call{Argv: argv, Dir: dir, Limit: gitLimit})
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	if res.Code != 0 {
		message := strings.TrimSpace(string(res.Stderr))
		// A mensagem é em inglês: o cmd põe LC_ALL=C.UTF-8 no ambiente.
		if strings.Contains(message, "not a git repository (or any") {
			return "", outsideGit(d.FS, dir, message)
		}
		return "", fmt.Errorf("git rev-parse saiu %d: %s", res.Code, message)
	}
	// Só a quebra final sai: a pasta pode terminar em espaço. Um git anterior
	// ao 2.31 devolve o próprio --path-format numa linha a mais.
	out := strings.TrimSuffix(string(res.Stdout), "\n")
	if strings.Contains(out, "\n") || !filepath.IsAbs(out) {
		return "", fmt.Errorf("git rev-parse respondeu %q; é preciso o git 2.31 ou mais novo", out)
	}
	return out, nil
}

// outsideGit confirma o "não é repositório": com um .git à vista, na pasta ou
// acima, o repositório está ilegível ou quebrado. A busca para onde o git
// parou: o que há além do ponto de montagem não é deste projeto.
func outsideGit(fsys host.ReadFS, dir, message string) error {
	beyond := gitBoundary(message)
	for at := dir; at != beyond; at = filepath.Dir(at) {
		_, err := fsys.Stat(filepath.Join(at, ".git"))
		switch {
		case err == nil:
			return fmt.Errorf("há um .git em %s, mas o git diz: %s", at, message)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("%w; o git diz: %s", err, message)
		}
		if at == filepath.Dir(at) {
			return nil
		}
	}
	return nil
}

// gitBoundary devolve a primeira pasta que o git não olhou, a que fica acima
// do ponto de montagem; "" quando ele não diz que parou num.
func gitBoundary(message string) string {
	_, rest, _ := strings.Cut(message, "(or any parent up to mount point ")
	boundary, _, found := strings.Cut(rest, ")\nStopping at filesystem boundary")
	if !found {
		return ""
	}
	return boundary
}
