package wsl

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

// O que o keep.sh põe na distro. O link, lido, é a própria unit.
const (
	savedFile   = "/etc/devstack/hosts.bloco"
	restoreFile = "/etc/devstack/hosts.sh"
	unitFile    = "/etc/systemd/system/devstack-hosts.service"
	unitLink    = "/etc/systemd/system/multi-user.target.wants/devstack-hosts.service"
)

// keeper é o que repõe os nomes a cada início (ADR 0029, item 8); o zero é nada.
type keeper struct{ unit, link, restore, block string }

// keeperOf é como tem de estar para repor esses nomes.
func keeperOf(names []string) keeper {
	if len(names) == 0 {
		return keeper{}
	}
	return keeper{hostsUnit, hostsUnit, restoreScript, strings.Join(append([]string{hostsBegin}, names...), "\n"+localAddr+" ") + "\n" + hostsEnd + "\n"}
}

func (k keeper) keeps(name string) bool {
	return strings.Contains(k.block, "\n"+localAddr+" "+name+"\n") && k == keeper{hostsUnit, hostsUnit, restoreScript, k.block}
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

// bare diz que não há systemd: a unit não rodaria, e não é exigida nem instalada.
func (r *reader) bare() bool {
	_, err := r.files.Stat("/run/systemd/system")
	return errors.Is(err, fs.ErrNotExist)
}

// keep deixa a unit repondo esses nomes, por um script de root próprio (ADR 0029, item 8), e diz se mudou algo.
func (p *platform) keep(ctx context.Context, names []string) (bool, error) {
	if p.read.bare() {
		names = nil
	}
	if now, err := p.read.keeper(); err != nil || now == keeperOf(names) {
		return false, err
	}
	res, err := p.read.run(ctx, host.Call{
		Argv:  []string{"env", "LC_ALL=C", "sh", "-c", keepScript, "sh", "", hostsUnit, restoreScript},
		Stdin: []byte(keeperOf(names).block), Limit: time.Minute, Root: true,
	})
	if err == nil && res.Code == 0 {
		return true, nil
	}
	return false, fmt.Errorf("guardar os nomes que o WSL apaga do /etc/hosts: %w",
		cmp.Or(err, fmt.Errorf("código %d: %s", res.Code, oneLine(strings.TrimSpace(string(res.Stderr))))))
}
