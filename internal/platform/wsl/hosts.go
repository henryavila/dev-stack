package wsl

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

// O que o keep.sh põe na distro. O link diz que a unit está ligada: lido, é ela.
const (
	savedFile   = "/etc/devstack/hosts.bloco"
	restoreFile = "/etc/devstack/hosts.sh"
	unitFile    = "/etc/systemd/system/devstack-hosts.service"
	unitLink    = "/etc/systemd/system/multi-user.target.wants/devstack-hosts.service"
)

// keeper é o que repõe os nomes no /etc/hosts a cada início do WSL (ADR 0029,
// item 8). O valor zero é não haver nada.
type keeper struct{ unit, link, restore, block string }

// keeperOf é como tem de estar para repor esses nomes.
func keeperOf(names []string) keeper {
	if len(names) == 0 {
		return keeper{}
	}
	line := "\n" + localAddr + " "
	return keeper{hostsUnit, hostsUnit, restoreScript, hostsBegin + line + strings.Join(names, line) + "\n" + hostsEnd + "\n"}
}

// keeps diz se o próximo início repõe name.
func (k keeper) keeps(name string) bool {
	return k.unit == hostsUnit && k.link == hostsUnit && k.restore == restoreScript && strings.Contains(k.block, "\n"+localAddr+" "+name+"\n")
}

// keeper lê o que está na distro.
func (r *reader) keeper() (k keeper, err error) {
	for name, into := range map[string]*string{unitFile: &k.unit, unitLink: &k.link, restoreFile: &k.restore, savedFile: &k.block} {
		text, errRead := r.files.ReadFile(name)
		*into = string(text)
		if !errors.Is(errRead, fs.ErrNotExist) {
			err = errors.Join(err, errRead)
		}
	}
	return k, err
}

// keep deixa a unit repondo esses nomes, ou sem unit se não há nenhum, e diz se
// mudou algo.
// escolha do executor: um script de root só, com o texto na linha de comando,
// porque a gravação de root do linux não se alcança daqui (ADR 0002).
func (p *platform) keep(ctx context.Context, names []string) (bool, error) {
	want := keeperOf(names)
	if now, err := p.read.keeper(); err != nil || now == want {
		return false, err
	}
	res, err := p.read.run(ctx, host.Call{
		Argv:  []string{"env", "LC_ALL=C", "sh", "-c", keepScript, "sh", "", hostsUnit, restoreScript},
		Stdin: []byte(want.block), Limit: time.Minute, Root: true,
	})
	if err == nil && res.Code != 0 {
		err = fmt.Errorf("código %d: %s", res.Code, oneLine(strings.TrimSpace(string(res.Stderr))))
	}
	if err != nil {
		return false, fmt.Errorf("guardar os nomes que o WSL apaga do /etc/hosts: %w", err)
	}
	return true, nil
}
