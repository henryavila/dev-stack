package main

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

// keepUnit deixa no disco o que o keep.sh do adaptador wsl deixaria; sem bloco,
// tira tudo. O script de verdade é do TestHostsKeep, em e2e/suite.
func keepUnit(disk host.FS, unit, restore, block string) error {
	const units = "/etc/systemd/system/"
	var err error
	for name, text := range map[string]string{
		units + "devstack-hosts.service": unit, units + "multi-user.target.wants/devstack-hosts.service": unit,
		"/etc/devstack/hosts.sh": restore, "/etc/devstack/hosts.bloco": block,
	} {
		if block == "" {
			if errGone := disk.Remove(name); !errors.Is(errGone, fs.ErrNotExist) {
				err = errors.Join(err, errGone)
			}
			continue
		}
		err = errors.Join(err, disk.MkdirAll(path.Dir(name), 0o755), disk.WriteFile(name, []byte(text), 0o644))
	}
	return err
}

// unitExec atende a chamada de root do EditHosts no disco dado; o resto segue.
type unitExec struct {
	host.Exec
	disk host.FS
}

func (u unitExec) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if c.Root {
		return host.Result{}, keepUnit(u.disk, c.Argv[7], c.Argv[8], string(c.Stdin))
	}
	return u.Exec.Run(ctx, c)
}

func ofUnit(name string) bool {
	return strings.HasPrefix(name, "/etc/devstack/") || strings.HasPrefix(name, "/etc/systemd/")
}

// unitDisk lê a unit do disco dela, e o resto do disco do caso.
type unitDisk struct {
	host.FS
	unit host.FS
}

func (d unitDisk) ReadFile(name string) ([]byte, error) {
	if ofUnit(name) {
		return d.unit.ReadFile(name)
	}
	return d.FS.ReadFile(name)
}

// unitReadDisk é o unitDisk de quem só lê.
type unitReadDisk struct {
	host.ReadFS
	unit host.ReadFS
}

func (d unitReadDisk) ReadFile(name string) ([]byte, error) {
	if ofUnit(name) {
		return d.unit.ReadFile(name)
	}
	return d.ReadFS.ReadFile(name)
}
