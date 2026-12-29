package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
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
	return sealScope(id, "fixture-a", item, kind, path, text)
}

func sealScope(id *age.HybridIdentity, scope, item, kind, path, text string) ([]byte, error) {
	return sealFor([]age.Recipient{id.Recipient()}, scope, item, kind, path, text)
}

// openSealed diz se id abre raw.
func openSealed(id *age.HybridIdentity, raw string) error {
	r, err := age.Decrypt(armor.NewReader(strings.NewReader(raw)), id)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, r)
	return err
}

func sealFor(to []age.Recipient, scope, item, kind, path, text string) ([]byte, error) {
	plain, err := json.Marshal(map[string]any{"schema": 1, "scope": scope, "items": map[string]any{
		item: map[string]any{"kind": kind, "files": []any{map[string]any{
			"path": path, "mode": "0600", "data": base64.StdEncoding.EncodeToString([]byte(text)),
		}}},
	}})
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	arm := armor.NewWriter(&out)
	w, err := age.Encrypt(arm, to...)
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
	const tip, blob = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	git := func(out string, args ...string) testkit.Step {
		return testkit.Step{Call: host.Call{
			Argv: append([]string{"git", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...), Dir: clone, Limit: time.Minute,
		}, Result: host.Result{Stdout: []byte(out)}}
	}
	sent := []testkit.Step{
		git("branch.main.merge refs/heads/main\n", "config", "--local", "--get-regexp", `^branch\..*\.merge$`),
		git(tip+"\n", "for-each-ref", "--format=%(objectname)", "refs/remotes/origin/main"),
		git(blob+"\n", "hash-object", "--path=fixture-a.age", "--", clone+"/fixture-a.age"),
		git("100644 blob "+blob+"\tfixture-a.age\n", "ls-tree", tip, "--", "fixture-a.age"),
	}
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
		Script: testkit.Script{Create: append(sent, ignored), Present: []testkit.Step{ignored}},
	}
}
