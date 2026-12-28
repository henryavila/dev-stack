// Package site é o provider do tipo site: um site .test servido pelo nginx, com
// o certificado da CA local e o nome no hosts (ADR 0001; ADR 0028, item 3).
package site

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// O que o Observe devolve no lugar do que não conferiu, para o plano dizer o
// motivo do rewrite.
const (
	attrConf      = "conf"
	confDifferent = "diferente"
	attrCert      = "cert"
	certExpiring  = "vencendo"
)

// Describe não declara comando: só fala com o FS e a Platform.
func Describe() provider.Descriptor {
	return provider.Descriptor{Kind: domain.KindSite, Removal: domain.RemovalTested}
}

type observer struct{ ro host.ReadPorts }

// NewObserver observa pelas portas de leitura.
func NewObserver(ro host.ReadPorts) provider.Observer {
	ro.Home = path.Clean(ro.Home)
	return observer{ro}
}

// Observe devolve cada atributo que conferiu no host: o domain e os aliases
// quando os nomes estão no hosts, o root quando o servidor web chega à pasta e o
// https quando o certificado serve. O .conf diferente não confere nenhum.
func (o observer) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	want, err := parseAsk(r)
	if err != nil {
		return domain.State{}, err
	}
	seen, err := look(ctx, o.ro, want)
	if err != nil || !seen.exists {
		return domain.State{}, err
	}
	if !seen.conf {
		return domain.State{Exists: true, Spec: map[string]string{attrConf: confDifferent}}, nil
	}
	spec := map[string]string{attrTemplate: r.Spec[attrTemplate]}
	if seen.cert {
		spec[attrHTTPS] = r.Spec[attrHTTPS]
	} else if want.tls() {
		spec[attrCert] = certExpiring
	}
	hosts, err := o.ro.Platform.Hosts(ctx)
	if err != nil {
		return domain.State{}, err
	}
	missing := func(name string) bool { return !slices.Contains(hosts, name) }
	if !missing(want.id) {
		spec[attrDomain] = r.Spec[attrDomain]
	}
	if !slices.ContainsFunc(want.names[1:], missing) {
		spec[attrAliases] = r.Spec[attrAliases]
	}
	ready, err := o.rootReady(ctx, want.root)
	if err != nil {
		return domain.State{}, err
	}
	if ready {
		spec[attrRoot] = r.Spec[attrRoot]
	}
	return domain.State{Exists: true, Spec: spec}, nil
}

// rootReady diz se o servidor web chega à raiz.
func (o observer) rootReady(ctx context.Context, root string) (bool, error) {
	why, err := checkRoot(o.ro.FS, o.ro.Home, root)
	if err != nil || why != "" {
		return false, err
	}
	dirs, _ := folders(o.ro.Home, root)
	shut, err := closed(ctx, o.ro.Platform, dirs)
	return len(shut) == 0, err
}

// sight é o site do host comparado com o pedido.
type sight struct {
	exists bool
	conf   bool   // o .conf é, byte a byte, o que o pedido geraria
	cert   bool   // o certificado serve; sem https, não há nenhum
	want   []byte // o .conf do pedido
}

func look(ctx context.Context, ro host.ReadPorts, a ask) (sight, error) {
	cert, key := ro.Platform.SitePaths(a.id)
	conf, err := confFor(a, cert, key)
	if err != nil {
		return sight{}, err
	}
	st, err := ro.Platform.Site(ctx, a.id)
	if err != nil {
		return sight{}, err
	}
	s := sight{exists: st.Exists, conf: bytes.Equal(st.Conf, conf), cert: len(st.CertPEM) == 0, want: conf}
	if a.tls() && s.exists {
		ca, err := readCA(ro.FS, ro.Data)
		if err != nil {
			return sight{}, err
		}
		s.cert = serves(st.CertPEM, ca, a.names, ro.Clock.Now())
	}
	return s, nil
}

type applier struct{ rw host.Ports }

// NewApplier aplica pelas portas completas.
func NewApplier(rw host.Ports) provider.Applier {
	rw.Home = path.Clean(rw.Home)
	return applier{rw}
}

// Apply grava ou tira o site.
func (a applier) Apply(ctx context.Context, act domain.Action) error {
	if act.Effect == domain.EffectDestructive {
		return a.remove(ctx, act.Resource)
	}
	want, err := parseAsk(act.Resource)
	if err != nil {
		return err
	}
	switch act.Effect {
	case domain.EffectRead:
		return nil
	case domain.EffectCreate, domain.EffectRewrite:
		return a.write(ctx, want)
	default:
		return fmt.Errorf("o provider site não aplica o efeito %q", act.Effect)
	}
}

// write confere tudo e faz o certificado antes de mudar o host. O site que já
// está como o pedido não é gravado de novo: falta só o que veio depois dele, na
// ordem de sempre, com o hosts no fim.
func (a applier) write(ctx context.Context, want ask) error {
	ref := domain.Ref{Kind: domain.KindSite, ID: want.id}
	why, err := checkRoot(a.rw.FS, a.rw.Home, want.root)
	if err != nil {
		return fmt.Errorf("%s: %w", ref, err)
	}
	if why != "" {
		return fmt.Errorf("%s: a raiz do site: %s", ref, why)
	}
	ro := host.ReadPorts{FS: a.rw.FS, Platform: a.rw.Platform, Clock: a.rw.Clock, Data: a.rw.Data}
	seen, err := look(ctx, ro, want)
	if err != nil {
		return err
	}
	var files host.SiteFiles
	stale := !seen.exists || !seen.conf || !seen.cert
	if stale && want.tls() {
		ca, err := readAuthority(a.rw.FS, a.rw.Data)
		if err != nil {
			return err
		}
		if files, err = ca.issue(want.names, a.rw.Clock.Now()); err != nil {
			return err
		}
	}
	if err := openRoot(ctx, a.rw.Platform, a.rw.Home, want.root); err != nil {
		return err
	}
	if stale {
		files.Conf = seen.want
		if err := a.rw.Platform.WriteSite(ctx, want.id, files); err != nil {
			return err
		}
	}
	return a.rw.Platform.EditHosts(ctx, want.names, nil)
}

// remove só olha os nomes: a raiz que sumiu ou que não vale não prende o site.
// A travessia fica, porque pode servir a outro.
func (a applier) remove(ctx context.Context, r domain.Resource) error {
	names, err := parseNames(r)
	if err != nil {
		return err
	}
	if err := a.rw.Platform.RemoveSite(ctx, r.ID); err != nil {
		return err
	}
	return a.rw.Platform.EditHosts(ctx, nil, names)
}
