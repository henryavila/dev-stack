package testkit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

const miseBlock = "# devstack:begin mise\neval\n# devstack:end mise\n"

func miseCall(args ...string) host.Call {
	return host.Call{Argv: append([]string{"mise"}, args...), Limit: time.Minute}
}

func curlCall() host.Call {
	return host.Call{Argv: []string{"curl", "-fsSL", "--proto", "=https", "https://exemplo.test/mise"}, Limit: time.Minute}
}

// runOK roda o comando e recusa o código diferente de 0.
func runOK(ctx context.Context, rw host.Ports, c host.Call) ([]byte, error) {
	res, err := rw.Exec.Run(ctx, c)
	if err != nil {
		return nil, err
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("%s: código %d", c.Argv[0], res.Code)
	}
	return res.Stdout, nil
}

// installNode é o create e o rewrite do tool: o runtime e a ativação.
func installNode(ctx context.Context, rw host.Ports) error {
	if _, err := runOK(ctx, rw, miseCall("install", "node@22")); err != nil {
		return err
	}
	return addBlock(rw)
}

// addBlock põe o bloco no .bashrc e, se existir, no .zshrc.
func addBlock(rw host.Ports) error {
	zsh := rw.Home + "/.zshrc"
	if _, err := rw.FS.Stat(zsh); err == nil {
		if err := addBlockTo(rw, zsh); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return addBlockTo(rw, rw.Home+"/.bashrc")
}

// addBlockTo põe o bloco no fim do arquivo, sem tocar no que é da pessoa.
func addBlockTo(rw host.Ports, name string) error {
	data, err := rw.FS.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := string(data)
	if strings.Contains(text, miseBlock) {
		return nil
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return rw.FS.WriteFile(name, []byte(text+miseBlock), 0o644)
}

// dropBlock tira só o bloco.
func dropBlock(_ context.Context, rw host.Ports) error {
	name := rw.Home + "/.bashrc"
	data, err := rw.FS.ReadFile(name)
	if err != nil {
		return err
	}
	return rw.FS.WriteFile(name, bytes.ReplaceAll(data, []byte(miseBlock), nil), 0o644)
}

func toolMock() mock {
	list, version := miseCall("ls", "--installed", "--json", "node"), miseCall("exec", "node@22", "--", "node", "--version")
	install := Step{Call: miseCall("install", "node@22")}
	return mock{
		Case: Case{
			Describe: describe(domain.KindTool, domain.RemovalNever,
				domain.Observation{Program: "mise", Prefix: []string{"ls"}, Limit: time.Minute},
				domain.Observation{Program: "mise", Prefix: []string{"exec"}, Limit: time.Minute}),
			Sample: domain.Resource{Kind: domain.KindTool, ID: "node", Spec: map[string]string{domain.SpecMin: "22"}},
			Script: Script{
				Create:  []Step{{Call: curlCall(), Result: host.Result{Stdout: []byte("binário")}}, install},
				Present: []Step{{Call: list, Result: host.Result{Stdout: []byte("[22]")}}, {Call: version}},
			},
			Repairs: []Repair{{
				Effect: domain.EffectRewrite,
				Break:  dropBlock,
				Check: func(_ context.Context, ro host.ReadPorts) error {
					data, err := ro.FS.ReadFile(ro.Home + "/.bashrc")
					if err == nil && !bytes.Contains(data, []byte(miseBlock)) {
						err = errors.New("sem o bloco")
					}
					return err
				},
				Script: []Step{install},
			}},
		},
		observe: func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
			if _, err := ro.FS.Stat(ro.Data + "/bin/mise"); errors.Is(err, fs.ErrNotExist) {
				return domain.State{}, nil
			}
			for _, c := range []host.Call{list, version} {
				if res, err := ro.Exec.Observe(ctx, c); err != nil || res.Code != 0 {
					return domain.State{}, err
				}
			}
			return domain.State{Exists: true}, nil
		},
		apply: map[domain.Effect]applyFunc{
			domain.EffectRewrite: installNode,
			domain.EffectCreate: func(ctx context.Context, rw host.Ports) error {
				binary, err := runOK(ctx, rw, curlCall())
				if err != nil {
					return err
				}
				if err := putFile(rw.FS, rw.Data+"/bin/mise", binary); err != nil {
					return err
				}
				return installNode(ctx, rw)
			},
		},
	}
}

// askingTool pergunta no create se já há um runtime; o código 1 é o "não".
func askingTool() mock {
	m, ask := toolMock(), miseCall("which", "node")
	m.Script.Create = append([]Step{{Call: ask, Result: host.Result{Code: 1}}}, m.Script.Create...)
	create := m.apply[domain.EffectCreate]
	return m.with(domain.EffectCreate, func(ctx context.Context, rw host.Ports) error {
		if _, err := rw.Exec.Run(ctx, ask); err != nil {
			return err
		}
		return create(ctx, rw)
	})
}
