package linux

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	sitesDir   = "/etc/devstack/sites"
	enabledDir = "/etc/nginx/sites-enabled"
)

// sitePaths são os arquivos de um site. O pending existe enquanto uma gravação
// ou uma remoção não terminou: se o processo morre no meio, é ele que faz a
// próxima execução refazer o site, em vez de achar que o .conf do disco é o que
// o nginx está servindo.
type sitePaths struct{ conf, cert, key, pending string }

func pathsOf(id string) sitePaths {
	base := sitesDir + "/" + id
	return sitePaths{conf: enabledDir + "/devstack-" + id + ".conf", cert: base + ".crt", key: base + ".key",
		pending: base + ".pendente"}
}

// all tem o .conf primeiro: ele é quem cita os outros dois.
func (s sitePaths) all() []string { return []string{s.conf, s.cert, s.key} }

// sweepSite apaga tudo o que uma gravação do site pode ter deixado, desta vez
// ou de outra: a chave pode estar em qualquer um. last sai por último.
func (p *platform) sweepSite(ctx context.Context, what string, s sitePaths, last ...string) error {
	var left []string
	for _, name := range s.all() {
		if err := p.dropTemp(name); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		left = append(left, path.Join(newDir, stageName(name)), backupName(name))
	}
	return p.removeRoot(ctx, what, append(left, last...)...)
}

// sweepOld limpa a sobra de um processo que morreu. A pasta de root não se vê
// sem root: quem denuncia a sobra é a marca, que nasce antes dela e sai depois,
// ou um temporário.
func (p *platform) sweepOld(ctx context.Context, what, id string) error {
	s := pathsOf(id)
	for _, name := range []string{s.pending, p.tempName(s.conf), p.tempName(s.cert), p.tempName(s.key)} {
		there, err := p.exists(name)
		if err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		if there {
			return p.sweepSite(ctx, what, s)
		}
	}
	return nil
}

// SitePaths não tem erro para devolver: vazio para o id inválido.
func (r *reader) SitePaths(id string) (cert, key string) {
	if checkDomain(id) != nil {
		return "", ""
	}
	s := pathsOf(id)
	return s.cert, s.key
}

// Site não devolve o .conf do site que ficou pela metade: ele não é o que o
// nginx serve, e quem compara manda gravar de novo.
func (r *reader) Site(ctx context.Context, id string) (host.SiteState, error) {
	if err := cmp.Or(ctx.Err(), checkDomain(id)); err != nil {
		return host.SiteState{}, err
	}
	s := pathsOf(id)
	fail := func(err error) (host.SiteState, error) {
		return host.SiteState{}, fmt.Errorf("ler o site %s: %w", id, err)
	}
	pending, err := r.exists(s.pending)
	if err != nil {
		return fail(err)
	}
	conf, err := r.files.ReadFile(s.conf)
	if errors.Is(err, fs.ErrNotExist) && !pending {
		return host.SiteState{}, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fail(err)
	}
	cert, err := r.readMaybe(s.cert)
	if err != nil {
		return fail(err)
	}
	if pending {
		conf = nil
	}
	return host.SiteState{Exists: true, Conf: conf, CertPEM: cert}, nil
}

func (r *reader) exists(name string) (bool, error) {
	_, err := r.files.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// siteFile é um dos três arquivos durante a troca.
type siteFile struct {
	path  string
	had   bool // existia antes
	moved bool // o anterior está na pasta de root
}

// siteChange é a troca de um site. files segue a ordem de sitePaths.all: o .conf
// sai antes dos outros e volta depois.
type siteChange struct {
	sitePaths
	what    string
	files   []*siteFile
	resumed bool // já estava pendente: o conjunto do disco não é confiável
}

// openSite olha o que há do site e o marca como pendente. found é haver algum
// arquivo dele; sem nenhum, e sem create, nada muda.
func (p *platform) openSite(ctx context.Context, what, id string, create bool) (c *siteChange, found bool, err error) {
	c = &siteChange{sitePaths: pathsOf(id), what: what}
	if c.resumed, err = p.exists(c.pending); err != nil {
		return nil, false, fmt.Errorf("%s: %w", what, err)
	}
	found = c.resumed
	for _, name := range c.all() {
		had, err := p.exists(name)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", what, err)
		}
		found = found || had
		c.files = append(c.files, &siteFile{path: name, had: had})
	}
	if !found && !create {
		return c, false, nil
	}
	if err := p.rootDirs(ctx, what, sitesDir); err != nil {
		return nil, found, err
	}
	_, err = p.run(ctx, what, root(fileLimit, "touch", "--", c.pending))
	if err == nil || c.resumed || errors.Is(err, host.ErrNoRoot) {
		return c, found, err
	}
	// O cancelamento chega com o touch já feito: a marca não pode ficar num site
	// em que nada mudou.
	if rmErr := p.removeRoot(context.WithoutCancel(ctx), what, c.pending); rmErr != nil {
		err = errors.Join(err, partial("sobrou a marca "+c.pending, rmErr))
	}
	return nil, found, err
}

// WriteSite troca os três arquivos sem que o disco tenha, em nenhum passo, um
// .conf com o par de outro: o .conf sai primeiro e entra por último, e sem ele
// o nginx sobe com os outros sites. O que roda só muda no reload, depois de o
// nginx -t aprovar o que está no disco.
func (p *platform) WriteSite(ctx context.Context, id string, f host.SiteFiles) error {
	if err := cmp.Or(ctx.Err(), checkDomain(id)); err != nil {
		return err
	}
	f, err := checkFiles(f)
	if err != nil {
		return err
	}
	what := "gravar o site " + id
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.sweepOld(ctx, what, id); err != nil {
		return err
	}
	nginx, err := p.nginx(ctx)
	if err != nil {
		return err
	}
	if !nginx.up {
		return errors.New("o nginx não está de pé: o site não foi gravado")
	}
	// Com a 443 de outro, o nginx -t passa e o reload sai 0, mas o site não sobe.
	// escolha do executor: o ADR 0028 só pede a conferência ao subir o nginx.
	if len(f.CertPEM) != 0 {
		if err := p.checkPort(ctx, nginx.service); err != nil {
			return err
		}
	}
	c, _, err := p.openSite(ctx, what, id, true)
	if err != nil {
		return err
	}
	if err := p.replaceSite(ctx, c, f); err != nil {
		undo := p.undoSite(context.WithoutCancel(ctx), c)
		if undo != nil {
			return partial("o site "+id+" ficou pela metade no disco: repita", errors.Join(err, undo))
		}
		return partial("o site "+id+" não mudou", err)
	}
	if err := p.reload(ctx); err != nil {
		return partial("o site "+id+" foi gravado, mas falta recarregar o nginx", err)
	}
	if err := p.sweepSite(ctx, what, c.sitePaths, c.pending); err != nil {
		return partial("o site "+id+" está no ar, mas falta apagar as cópias", err)
	}
	return nil
}

// replaceSite tira o conjunto anterior, põe o novo e o testa.
func (p *platform) replaceSite(ctx context.Context, c *siteChange, f host.SiteFiles) error {
	if err := p.setAside(ctx, c); err != nil {
		return err
	}
	if len(f.CertPEM) != 0 {
		if err := p.writeRoot(ctx, c.cert, f.CertPEM, 0o644); err != nil {
			return err
		}
		if err := p.writeRoot(ctx, c.key, f.KeyPEM, 0o600); err != nil {
			return err
		}
	}
	if err := p.writeRoot(ctx, c.conf, f.Conf, 0o644); err != nil {
		return err
	}
	return p.testNginx(ctx)
}

// setAside leva os arquivos anteriores à pasta de root. O conjunto que ficou
// pela metade não volta: é apagado.
func (p *platform) setAside(ctx context.Context, c *siteChange) error {
	if c.resumed {
		if err := p.removeRoot(ctx, c.what, c.all()...); err != nil {
			return err
		}
		for _, f := range c.files {
			f.had = false
		}
		return nil
	}
	for _, f := range c.files {
		if !f.had {
			continue
		}
		err := p.move(ctx, c.what, f.path, backupName(f.path))
		if err != nil {
			// O cancelamento chega com o mv já feito: quem diz é o disco.
			there, statErr := p.exists(f.path)
			f.moved = statErr == nil && !there
			return errors.Join(err, statErr)
		}
		f.moved = true
	}
	return nil
}

// undoSite volta ao conjunto anterior e apaga as sobras. A marca só sai se ele
// voltou inteiro.
func (p *platform) undoSite(ctx context.Context, c *siteChange) error {
	if err := p.restoreSite(ctx, c); err != nil {
		return errors.Join(err, p.sweepSite(ctx, c.what, c.sitePaths))
	}
	return p.sweepSite(ctx, c.what, c.sitePaths, c.pending)
}

// restoreSite tira o .conf novo antes de tudo e repõe o anterior por último: se
// um passo falha, o disco fica sem o site, e o nginx continua subindo.
func (p *platform) restoreSite(ctx context.Context, c *siteChange) error {
	var added []string
	for _, f := range c.files {
		if f.moved || !f.had {
			added = append(added, f.path)
		}
	}
	if len(added) != 0 {
		if err := p.removeRoot(ctx, c.what, added...); err != nil {
			return err
		}
	}
	for _, i := range []int{1, 2, 0} {
		if f := c.files[i]; f.moved {
			if err := p.move(ctx, c.what, backupName(f.path), f.path); err != nil {
				return err
			}
		}
	}
	if c.resumed {
		return errors.New("a gravação anterior também não tinha terminado: não há conjunto bom para repor")
	}
	return nil
}

// RemoveSite pode repetir. Com o nginx parado, só apaga os arquivos. O par sai
// depois do reload: até lá, o nginx que roda ainda o cita.
func (p *platform) RemoveSite(ctx context.Context, id string) error {
	if err := cmp.Or(ctx.Err(), checkDomain(id)); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	what := "tirar o site " + id
	if err := p.sweepOld(ctx, what, id); err != nil {
		return err
	}
	c, found, err := p.openSite(ctx, what, id, false)
	if err != nil || !found {
		return err
	}
	if err := p.takeDown(ctx, c); err != nil {
		return partial("a remoção do site "+id+" não terminou", err)
	}
	return nil
}

func (p *platform) takeDown(ctx context.Context, c *siteChange) error {
	if err := p.removeRoot(ctx, c.what, c.conf); err != nil {
		return err
	}
	nginx, err := p.nginx(ctx)
	if err != nil {
		return err
	}
	if nginx.up {
		if err := p.testNginx(ctx); err != nil {
			return err
		}
		if err := p.reload(ctx); err != nil {
			return err
		}
	}
	return p.sweepSite(ctx, c.what, c.sitePaths, c.cert, c.key, c.pending)
}

type nginxState struct {
	service
	up bool
}

func (p *platform) nginx(ctx context.Context) (nginxState, error) {
	s, err := lookupService("nginx")
	if err != nil {
		return nginxState{}, err
	}
	_, up, err := p.unit(ctx, s.unit)
	return nginxState{service: s, up: up}, err
}

// testNginx confere tudo o que está no disco, de todos os sites.
func (p *platform) testNginx(ctx context.Context) error {
	_, err := p.run(ctx, "conferir a configuração do nginx", root(fileLimit, "nginx", "-t"))
	return err
}

// reload só roda depois do testNginx.
func (p *platform) reload(ctx context.Context) error {
	_, err := p.run(ctx, "recarregar o nginx", root(serviceLimit, "systemctl", "reload", "nginx"))
	return err
}
