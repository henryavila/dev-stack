package wsl

import (
	"cmp"
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

// A escrita é sempre o Linux primeiro e o Windows depois. O que já foi feito
// fica quando o outro lado falha: rodar de novo completa.

// begun tira de err o ErrNoRoot, que diz que nada mudou (ADR 0010), se algo mudou.
func begun(changed bool, err error) error {
	if changed && errors.Is(err, host.ErrNoRoot) {
		return fmt.Errorf("parte já está feita, mas falta %s", err.Error())
	}
	return err
}

// left diz o que faltou no Windows, com o Linux já pronto, e o que completa.
func left(what, command string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("no Linux está feito, mas no Windows falta %s: %w; rode %s de novo para completar", what, begun(true, err), command)
}

// certificate tira o DER do PEM. Outro bloco, como uma chave, não sai daqui.
func certificate(certPEM []byte) ([]byte, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("a CA não é um certificado PEM")
	}
	return block.Bytes, nil
}

// TrustCA leva na mesma elevação tudo o que falta no Windows. Por isso o
// EditHosts que vem depois dela não pede administrador.
func (p *platform) TrustCA(ctx context.Context, certPEM []byte) error {
	der, err := certificate(certPEM)
	if err != nil {
		return err
	}
	if err := p.Platform.TrustCA(ctx, certPEM); err != nil {
		return err
	}
	win, err := p.read.look(ctx)
	if err == nil {
		_, err = p.prepare(ctx, win, der)
	}
	return left("confiar na CA", "devstack install", err)
}

// UntrustCA só tira do Windows a CA que o devstack pôs lá.
func (p *platform) UntrustCA(ctx context.Context, certPEM []byte) error {
	der, err := certificate(certPEM)
	if err != nil {
		return err
	}
	if err := p.Platform.UntrustCA(ctx, certPEM); err != nil {
		return err
	}
	return left("tirar a CA", "o mesmo comando", p.untrust(ctx, der))
}

func (p *platform) untrust(ctx context.Context, der []byte) error {
	win, err := p.read.look(ctx)
	if err != nil {
		return err
	}
	trusted, err := win.trusts(der)
	if err != nil || !trusted {
		return err
	}
	if ours, err := win.ours(der); err != nil || !ours {
		return err
	}
	if win, err = p.elevate(ctx, win, modeUntrust, nil); err != nil {
		return err
	}
	if trusted, err = win.trusts(der); err == nil && trusted {
		err = errors.New("o comando elevado terminou bem, e a CA continua lá")
	}
	return err
}

// EditHosts parte da união dos blocos dos dois lados: o WSL refaz o /etc/hosts a
// cada início, sem o bloco, e o lado atrasado não pode apagar o nome de outro
// projeto. Sem a CA à mão, a elevação daqui leva só a tarefa e o script.
func (p *platform) EditHosts(ctx context.Context, add, remove []string) error {
	win, errWin := p.read.look(ctx)
	theirs, err := win.names()
	errWin = cmp.Or(errWin, err)
	names, err := p.union(ctx, theirs, add, remove)
	if err != nil {
		return err
	}
	// A remoção que já está feita não precisa da tarefa, nem de administrador.
	if errWin == nil && (len(add) > 0 || !slices.Equal(names, theirs)) {
		errWin = p.send(ctx, win, add, remove)
	}
	return left("mudar os nomes do arquivo hosts", "devstack install", errWin)
}

// union guarda para a unit, e depois põe no Linux, os nomes de lá menos os que saem.
func (p *platform) union(ctx context.Context, theirs, add, remove []string) ([]string, error) {
	if i := slices.IndexFunc(add, func(n string) bool { return !validName(n) }); i >= 0 {
		return nil, fmt.Errorf("não é um domínio .test: %q", add[i])
	}
	keep := slices.DeleteFunc(slices.Clone(theirs), func(n string) bool { return !validName(n) || slices.Contains(remove, n) })
	now, err := p.Platform.Hosts(ctx)
	if err != nil {
		return nil, err
	}
	next := slices.DeleteFunc(slices.Concat(now, add, keep), func(n string) bool { return slices.Contains(remove, n) })
	next = slices.Compact(slices.Sorted(slices.Values(next)))
	saved, err := p.keep(ctx, next)
	if err == nil {
		err = p.Platform.EditHosts(ctx, slices.Concat(add, keep), remove)
	}
	if err != nil {
		return nil, begun(saved, err)
	}
	// O linux pode ter acertado antes uma gravação cortada, com nomes que não se viam.
	names, err := p.Platform.Hosts(ctx)
	if err == nil && !slices.Equal(names, next) {
		_, err = p.keep(ctx, names)
	}
	return names, begun(true, err)
}

// send refaz a união depois da espera, em que outra distro pode ter posto um nome.
func (p *platform) send(ctx context.Context, win windows, add, remove []string) error {
	win, err := p.prepare(ctx, win, nil)
	theirs, errNames := win.names()
	if err = cmp.Or(err, errNames); err != nil {
		return err
	}
	names, err := p.union(ctx, theirs, add, remove)
	if err != nil || slices.Equal(names, theirs) {
		return err
	}
	return p.request(ctx, win, names)
}

// request entrega o pedido à tarefa e só aceita a resposta com o id dele.
func (p *platform) request(ctx context.Context, win windows, names []string) error {
	id := newID()
	text := "devstack-1 " + id + "\n" + strings.Join(append(slices.Clone(names), ""), "\n")
	win, err := p.read.talk(ctx, writeScript+lookScript, input(map[string]string{
		"sid": *win.SID, "request": text, "want": `"id":"` + id + `","code":`,
	}), requestLimit)
	if err != nil {
		return err
	}
	t, err := win.task()
	switch {
	case err != nil:
		return err
	case t.id == id && t.code == 0:
		return nil
	case t.id == id:
		return fmt.Errorf("a tarefa devstack-sync não aplicou o pedido: %s", t.reason)
	case t.id == "" && t.reason != "":
		return fmt.Errorf("a tarefa devstack-sync não respondeu em 30 s; o erro dela é: %s", t.reason)
	}
	return errors.New("a tarefa devstack-sync não respondeu em 30 s")
}

// validName é a regra do sync.ps1, com o limite do DNS em cada parte: um nome
// posto à mão no bloco do Windows não pode travar os outros.
func validName(name string) bool {
	const label = `[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?`
	return len(name) <= 253 && regexp.MustCompile(`\A(`+label+`\.)+test\z`).MatchString(name)
}
