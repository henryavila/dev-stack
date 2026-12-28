package tool

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

const (
	program      = "mise"
	lookLimit    = time.Minute
	fetchLimit   = 10 * time.Minute // de todas as tentativas juntas
	fetches      = 3                // o --retry do curl só repete o 429 e o 5xx, e não a conexão que cai
	installLimit = 15 * time.Minute
	maxPackage   = 150_000_000 // teto do pacote baixado, que hoje tem 70 MB
)

// release é o mise fixado (ADR 0028, item 3).
type release struct{ version, url, sum string }

// pinned devolve o mise da arquitetura; o vazio é "não há pacote para ela".
func pinned(arch string) release {
	return map[string]release{"amd64": {
		version: "2026.12.14",
		url:     "https://github.com/jdx/mise/releases/download/v2026.12.14/mise-v2026.12.14-linux-x64.tar.gz",
		sum:     "96d3df4db1da424866732d9b0c1b7341b9ecc7b8e683268b301369e7bd8321a3",
	}}[arch]
}

func (r release) supported() error {
	if r.url == "" {
		return errors.New("arquitetura não suportada: o devstack não tem um mise para ela")
	}
	return nil
}

// driver fala com o mise; entre o Observe e o Apply só muda a porta que roda os comandos.
type driver struct {
	fs   host.ReadFS
	run  func(ctx context.Context, c host.Call) (host.Result, error)
	data string
	home string
	rel  release
}

func binFolder(data string) string { return path.Join(data, "bin") }
func misePath(data string) string  { return path.Join(binFolder(data), program) }

// output roda c e devolve o stdout; código diferente de 0 é erro, com o fim do stderr.
func (d driver) output(ctx context.Context, c host.Call) (string, error) {
	res, err := d.run(ctx, c)
	if err == nil && res.Code != 0 {
		err = fmt.Errorf("código %d: %q", res.Code, clip(string(res.Stderr)))
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", strings.Join(c.Argv, " "), err)
	}
	return string(res.Stdout), nil
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	return strings.ToValidUTF8(s[max(0, len(s)-400):], "")
}

// call monta uma chamada ao mise. Ele leria a configuração da pessoa e a da pasta
// atual e das de cima, e com MISE_YES=1 confiaria na de um repositório qualquer: por
// isso o MISE_NO_CONFIG=1. As pastas dele ficam nos dados do devstack.
func (d driver) call(limit time.Duration, args ...string) host.Call {
	root := path.Join(d.data, program)
	return host.Call{
		Argv: append([]string{program}, args...), Limit: limit, Dir: binFolder(d.data),
		Env: []string{
			"MISE_DATA_DIR=" + root, "MISE_CACHE_DIR=" + path.Join(root, "cache"),
			"MISE_STATE_DIR=" + path.Join(root, "state"), "MISE_CONFIG_DIR=" + path.Join(root, "config"),
			// Não existe: sem ele, o install poria no node os pacotes de ~/.default-npm-packages.
			"MISE_NODE_DEFAULT_PACKAGES_FILE=" + path.Join(root, "sem-pacotes-padrao"), "MISE_NO_CONFIG=1", "MISE_YES=1",
		},
	}
}

// look é a chamada que só olha: sem rede, sem instalar o que falta, que é o padrão
// do mise exec, e sem gravar no cache: nem a limpeza por sorteio, nem a versão nova.
func (d driver) look(ctx context.Context, args ...string) (string, error) {
	c := d.call(lookLimit, args...)
	c.Env = append(c.Env, "MISE_OFFLINE=1", "MISE_AUTO_INSTALL=0", "MISE_CACHE_PRUNE_AGE=0s", "MISE_DISABLE_UPDATE_WARNING=1")
	return d.output(ctx, c)
}

// installed diz se o mise fixado está no lugar e, se há outra coisa, o que é.
// Sem o bit de execução, o PATH acharia outro mise: ele nem é chamado.
func (d driver) installed(ctx context.Context) (found string, ok bool, err error) {
	name := misePath(d.data)
	info, err := d.fs.Stat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", false, nil
	case err != nil:
		return "", false, err
	case !info.Mode().IsRegular():
		return "", false, fmt.Errorf("%q não é um arquivo: tire-o do lugar e repita", name)
	case info.Mode()&0o111 == 0:
		return "sem permissão de execução", false, nil
	}
	said, err := d.look(ctx, "--version")
	if err != nil {
		return "", false, fmt.Errorf("%w; se ele não roda, apague %q e repita", err, name)
	}
	version, _, _ := strings.Cut(strings.TrimSpace(said), " ")
	return "versão " + clip(version), version == d.rel.version, nil
}

// versions são os node instalados. O que não é uma versão de node, como um
// "ref:" que alguém pôs à mão, não conta e nunca vira argumento.
func (d driver) versions(ctx context.Context) ([]domain.Version, error) {
	said, err := d.look(ctx, "ls", "--installed", "--json", nodeID)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Version   string `json:"version"`
		Installed bool   `json:"installed"`
	}
	if err := json.Unmarshal([]byte(said), &rows); err != nil {
		return nil, fmt.Errorf("a lista do mise não se lê: %w", err)
	}
	var out []domain.Version
	for _, r := range rows {
		v, err := domain.ParseVersion(r.Version)
		if err == nil && r.Installed && full(v) && v.String() == r.Version {
			out = append(out, v)
		}
	}
	return out, nil
}

// newest é a maior versão que cabe no pedido e, sem nenhuma, a maior de todas.
func newest(all []domain.Version, a ask) (best domain.Version, fits bool) {
	for _, v := range all {
		if good := a.fits(v); good && !fits || good == fits && v.Compare(best) > 0 {
			best, fits = v, good
		}
	}
	return best, fits
}

// runs confere que a versão instalada roda. A que não roda é erro, e não "não
// existe": o mise não a instalaria de novo.
func (d driver) runs(ctx context.Context, v domain.Version) error {
	said, err := d.look(ctx, "exec", nodeID+"@"+v.String(), "--", nodeID, "--version")
	if err == nil && strings.TrimSpace(said) != "v"+v.String() {
		err = fmt.Errorf("respondeu %q", clip(said))
	}
	if err != nil {
		return fmt.Errorf("o node %s está instalado e não roda: %w; apague %q e rode devstack install",
			v, err, path.Join(d.data, program, "installs", nodeID, v.String()))
	}
	return nil
}

// download devolve o binário fixado, sem gravar nada: o pacote fica na memória,
// e só é aberto depois de o SHA-256 conferir.
func (d driver) download(ctx context.Context) ([]byte, error) {
	if err := d.rel.supported(); err != nil {
		return nil, err
	}
	end := time.Now().Add(fetchLimit)
	argv := []string{"curl", "-fsSL", "--retry", "2", "--proto", "=https", "--max-filesize", fmt.Sprint(maxPackage), d.rel.url}
	pkg, err := d.output(ctx, host.Call{Limit: fetchLimit, Argv: argv})
	for n := 1; n < fetches && err != nil && !strings.Contains(err.Error(), d.rel.url+": código 22:"); n++ {
		rest, stop := context.WithTimeout(ctx, min(2*time.Second, time.Until(end)))
		<-rest.Done()
		stop()
		if left := time.Until(end); left > 0 && ctx.Err() == nil {
			pkg, err = d.output(ctx, host.Call{Limit: left, Argv: argv})
		}
	}
	if err != nil {
		return nil, err
	}
	if got := sha256.Sum256([]byte(pkg)); hex.EncodeToString(got[:]) != d.rel.sum {
		return nil, fmt.Errorf("o pacote do mise %s veio com outro SHA-256 (%x, em %d bytes); nada foi instalado: "+
			"confira a rede e repita", d.rel.version, got, len(pkg))
	}
	return unpack(pkg, maxPlain)
}
