package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	vaultRepo  = "https://github.com/dono/nome.git"
	vaultClone = "/vault/cf9c038d9fff/" // em Data: o começo do SHA-256 da URL
)

// sealItem cifra um cofre com um item só, de um arquivo, no formato do ADR 0031, item 2. O cmd
// não importa o seal: o formato é escrito aqui de novo, a partir do ADR.
func sealItem(id *age.HybridIdentity, item, kind, path, text string) ([]byte, error) {
	plain, err := json.Marshal(map[string]any{"schema": 1, "scope": "fixture-a", "items": map[string]any{
		item: map[string]any{"kind": kind, "files": []any{map[string]any{
			"path": path, "mode": "0600", "data": base64.StdEncoding.EncodeToString([]byte(text)),
		}}},
	}})
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	arm := armor.NewWriter(&out)
	w, err := age.Encrypt(arm, id.Recipient())
	if err != nil {
		return nil, err
	}
	_, err = w.Write(plain)
	err = errors.Join(err, w.Close(), arm.Close())
	return out.Bytes(), err
}

func envItem(dir, repo string) domain.Resource {
	return domain.Resource{Kind: domain.KindVaultItem, ID: "fixture-a/env", Spec: map[string]string{
		"kind": "env-file", "path": ".env", "repo": repo, "scope": "fixture-a", "dir": dir, "except": "",
	}}
}

// vaultCase é um .env num projeto que o git ignora, com o cofre já clonado e a
// identidade na máquina.
func vaultCase() testkit.Case {
	const project = "/home/pessoa/projeto"
	ignored := testkit.Step{Call: host.Call{
		Argv: []string{"git", "-c", "core.fsmonitor=false", "check-ignore", "-q", "--", "./.env"}, Dir: project, Limit: time.Second,
	}}
	const clone = "/home/pessoa/.local/share/devstack/vault/cf9c038d9fff"
	sent := testkit.Step{Call: host.Call{
		Argv: []string{"git", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false",
			"status", "--porcelain=v2", "--branch", "--untracked-files=all", "--", "fixture-a.age"},
		Dir: clone, Limit: time.Minute,
	}, Result: host.Result{Stdout: []byte("# branch.ab +0 -0\n")}}
	return testkit.Case{
		Sample: envItem(project, vaultRepo),
		Prepare: func(_ context.Context, rw host.Ports) error {
			id, err := age.GenerateHybridIdentity()
			if err != nil {
				return err
			}
			sealed, err := sealItem(id, "env", "env-file", ".env", "APP_NAME=fixture\n")
			if err != nil {
				return fmt.Errorf("cifrar o exemplo: %w", err)
			}
			return errors.Join(
				rw.FS.MkdirAll(project+"/.git", 0o755),
				rw.FS.MkdirAll(rw.Data+vaultClone, 0o700),
				rw.FS.WriteFile(rw.Data+vaultClone+"fixture-a.age", sealed, 0o600),
				rw.FS.WriteFile(rw.Data+"/identity.txt", []byte(id.String()), 0o600),
			)
		},
		Script: testkit.Script{Create: []testkit.Step{ignored, sent}, Present: []testkit.Step{ignored}},
	}
}
