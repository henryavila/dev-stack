package main

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/platform/wsl"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/provider/ca"
	"github.com/henryavila/dev-stack/internal/provider/site"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// diskWindows é um Windows já instalado que guarda a CA e cada nome num arquivo
// do disco do teste: o harness de contrato vê cada mudança.
type diskWindows struct{ fs host.ReadFS }

const windowsState = "/mnt/c/estado"

// foreignCA termina o nome da CA que não é do devstack: sem o SHA-1, ela não
// está na lista das que ele pôs.
const foreignCA = "-"

func (d diskWindows) Observe(context.Context, host.Call) (host.Result, error) { return d.answer("") }

func (d diskWindows) answer(id string) (host.Result, error) {
	names, errNames := d.fs.ReadDir(windowsState + "/nomes")
	roots, errRoots := d.fs.ReadDir(windowsState + "/cas")
	sync, errSync := d.fs.ReadFile(windowsState + "/sync")
	block := "# devstack:begin\r\n"
	for _, n := range names {
		block += "127.0.0.1 " + n.Name() + "\r\n"
	}
	var sha256s, sha1s []string
	for _, r := range roots {
		a, b, _ := strings.Cut(r.Name(), "-")
		sha256s, sha1s = append(sha256s, a), append(sha1s, b)
	}
	text, err := json.Marshal(map[string]string{
		"now": "2026-12-28T12:00:00Z", "sid": "S-1-5-21-1", "sync": string(sync), "setup": "EXIT=0 " + id,
		"status": `{"heartbeat":"2026-12-28T12:00:00Z","id":"` + id + `","code":0,"error":""}`,
		"ca":     strings.Join(sha1s, "\n"), "roots": strings.Join(sha256s, " "),
		"hosts": base64.StdEncoding.EncodeToString([]byte(block + "# devstack:end\r\n")),
	})
	return host.Result{Stdout: append([]byte("#devstack-leitura-1#"), text...)}, errors.Join(errNames, errRoots, errSync, err)
}

// diskWindowsWriter faz também o que o write.ps1 pede.
type diskWindowsWriter struct{ rw host.FS }

func (d diskWindowsWriter) Run(_ context.Context, c host.Call) (host.Result, error) {
	if c.Root {
		return host.Result{}, keepUnit(d.rw, c.Argv[7], c.Argv[8], string(c.Stdin))
	}
	in := map[string]string{}
	for line := range strings.Lines(string(c.Stdin)) {
		name, text, _ := strings.Cut(strings.TrimSpace(line), " ")
		value, err := base64.StdEncoding.DecodeString(text)
		if err != nil {
			return host.Result{}, err
		}
		in[name] = string(value)
	}
	id := ""
	put := func(name, text string) error { return d.rw.WriteFile(windowsState+"/"+name, []byte(text), 0o600) }
	clean := func(dir string) error {
		entries, err := d.rw.ReadDir(windowsState + "/" + dir)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), foreignCA) {
				continue
			}
			err = errors.Join(err, d.rw.Remove(windowsState+"/"+dir+"/"+e.Name()))
		}
		return err
	}
	var err error
	switch values := regexp.MustCompile(`'([^' ]*)'`).FindAllStringSubmatch(in["line"][strings.LastIndex(in["line"], "}")+1:], -1); {
	case len(values) == 6:
		id = values[3][1]
		switch der := []byte(in["ca"]); {
		case values[2][1] == "untrust":
			err = clean("cas")
		case len(der) != 0:
			err = errors.Join(clean("cas"), put(fmt.Sprintf("cas/%X-%X", sha256.Sum256(der), sha1.Sum(der)), ""))
		}
		if values[2][1] == "install" {
			err = errors.Join(err, put("sync", values[4][1]))
		}
	case in["request"] != "":
		lines := strings.Fields(in["request"])
		id, err = lines[1], clean("nomes")
		for _, name := range lines[2:] {
			err = errors.Join(err, put("nomes/"+name, ""))
		}
	}
	if err != nil {
		return host.Result{}, err
	}
	return diskWindows{d.rw}.answer(id)
}

// onWindows guarda a unit do /etc/hosts em unit, fora do disco do caso.
func onWindows(p host.Platform, rw host.Ports, unit host.FS) host.Platform {
	return wsl.New(p, host.Ports{FS: unitDisk{rw.FS, unit}, Exec: unitExec{diskWindowsWriter{rw.FS}, unit}})
}

// O contrato dos providers que falam com o Windows, com o adaptador wsl sobre o
// Linux do testkit: o que o create põe nos dois lados, a remoção tira dos dois.
// A unit que repõe os nomes é da plataforma, como o /etc/hosts do testkit, e não
// do provider: mora num disco à parte, novo a cada Prepare.
func TestContratoNoWindows(t *testing.T) {
	plain := samples()
	wrap := func(c testkit.Case, describe func() provider.Descriptor, observer func(host.ReadPorts) provider.Observer,
		applier func(host.Ports) provider.Applier) testkit.Case {
		var unit host.FS
		c.Describe = describe
		c.NewObserver = func(ro host.ReadPorts) provider.Observer {
			ro.Platform = wsl.NewRead(ro.Platform, host.ReadPorts{FS: unitReadDisk{ro.FS, unit}, Exec: diskWindows{ro.FS}})
			return observer(ro)
		}
		c.NewApplier = func(rw host.Ports) provider.Applier {
			rw.Platform = onWindows(rw.Platform, rw, unit)
			return applier(rw)
		}
		before := c.Prepare
		c.Prepare = func(ctx context.Context, rw host.Ports) error {
			unit = testkit.NewFS()
			for name, text := range map[string]string{
				"/proc/mounts": `C:\134 /mnt/c 9p rw,aname=drvfs 0 0` + "\n", "/proc/sys/fs/binfmt_misc/WSLInterop": "enabled\n",
				"/mnt/c/" + shellDir + "/powershell.exe": "", "/proc/self/stat": "1 (x) S 1 1 1 5 1\n", windowsState + "/sync": "",
			} {
				if err := errors.Join(rw.FS.MkdirAll(path.Dir(name), 0o755), rw.FS.WriteFile(name, []byte(text), 0o644)); err != nil {
					return err
				}
			}
			err := errors.Join(rw.FS.MkdirAll("/run/systemd/system", 0o755), rw.FS.MkdirAll(windowsState+"/cas", 0o755), rw.FS.MkdirAll(windowsState+"/nomes", 0o755),
				onWindows(rw.Platform, rw, unit).EditHosts(ctx, []string{"vizinho.test"}, nil))
			if err == nil && before != nil {
				err = before(ctx, rw)
			}
			return err
		}
		return c
	}
	testkit.Contract(t, []testkit.Case{
		wrap(plain[domain.KindCA], ca.Describe, ca.NewObserver, ca.NewApplier),
		wrap(plain[domain.KindSite], site.Describe, site.NewObserver, site.NewApplier),
	}, slices.DeleteFunc(domain.ResourceKinds(), func(k domain.ResourceKind) bool {
		return k == domain.KindCA || k == domain.KindSite
	}))
}
