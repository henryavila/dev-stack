package testkit

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// Os providers daqui seguem o ADR 0028, item 3: o harness tem de aprovar todos.
// Os testes de defeito trocam uma função de um deles.

type applyFunc func(ctx context.Context, rw host.Ports) error

// mock é um provider feito de funções, com o Case dele.
type mock struct {
	Case
	observe func(ctx context.Context, ro host.ReadPorts) (domain.State, error)
	apply   map[domain.Effect]applyFunc
}

type mockObserver struct {
	m  mock
	ro host.ReadPorts
}

func (o mockObserver) Observe(ctx context.Context, _ domain.Resource) (domain.State, error) {
	return o.m.observe(ctx, o.ro)
}

type mockApplier struct {
	m  mock
	rw host.Ports
}

func (a mockApplier) Apply(ctx context.Context, act domain.Action) error {
	if fn := a.m.apply[act.Effect]; fn != nil {
		return fn(ctx, a.rw)
	}
	if act.Effect == domain.EffectRead {
		return nil
	}
	return fmt.Errorf("efeito não suportado: %q", act.Effect)
}

// run devolve as falhas do harness com esse provider só.
func (m mock) run(t *testing.T) *recTB {
	t.Helper()
	rec := &recTB{TB: t}
	m.NewObserver = func(ro host.ReadPorts) provider.Observer { return mockObserver{m, ro} }
	m.NewApplier = func(rw host.Ports) provider.Applier { return mockApplier{m, rw} }
	kind := m.Describe().Kind
	pending := slices.DeleteFunc(domain.ResourceKinds(), func(k domain.ResourceKind) bool { return k == kind })
	Contract(rec, []Case{m.Case}, pending)
	return rec
}

func describe(kind domain.ResourceKind, removal domain.Removal, decl ...domain.Observation) func() provider.Descriptor {
	return func() provider.Descriptor {
		return provider.Descriptor{Kind: kind, Removal: removal, Observations: decl}
	}
}

func packageMock() mock {
	return mock{
		Case: Case{
			Describe: describe(domain.KindPackage, domain.RemovalNever),
			Sample:   domain.Resource{Kind: domain.KindPackage, ID: "acl"},
		},
		observe: func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
			st, err := ro.Platform.Package(ctx, "acl")
			return domain.State{Exists: st.Installed}, err
		},
		apply: map[domain.Effect]applyFunc{
			domain.EffectCreate: func(ctx context.Context, rw host.Ports) error { return rw.Platform.InstallPackage(ctx, "acl") },
		},
	}
}

// serviceMock existe quando está instalado: remover para e desabilita, e o
// recurso continua existindo.
func serviceMock(id string) mock {
	return mock{
		Case: Case{
			Describe: describe(domain.KindService, domain.RemovalTested),
			Sample:   domain.Resource{Kind: domain.KindService, ID: id},
			Repairs: []Repair{{
				Effect: domain.EffectStart,
				Break:  func(ctx context.Context, rw host.Ports) error { return rw.Platform.RemoveService(ctx, id) },
				Check: func(ctx context.Context, ro host.ReadPorts) error {
					st, err := ro.Platform.Service(ctx, id)
					if err == nil && !st.Active {
						err = errors.New("parado")
					}
					return err
				},
			}},
		},
		observe: func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
			st, err := ro.Platform.Service(ctx, id)
			return domain.State{Exists: st.Installed}, err
		},
		apply: map[domain.Effect]applyFunc{
			domain.EffectCreate: func(ctx context.Context, rw host.Ports) error {
				st, err := rw.Platform.Service(ctx, id)
				if err != nil {
					return err
				}
				if _, err := domain.ParseVersion(st.Candidate); err != nil {
					return err
				}
				return rw.Platform.InstallService(ctx, id)
			},
			domain.EffectStart:       func(ctx context.Context, rw host.Ports) error { return rw.Platform.StartService(ctx, id) },
			domain.EffectDestructive: func(ctx context.Context, rw host.Ports) error { return rw.Platform.RemoveService(ctx, id) },
		},
	}
}

func caPaths(data string) (cert, key string) { return data + "/ca/ca.crt", data + "/ca/ca.key" }

func createCA(ctx context.Context, rw host.Ports) error {
	cert, key, err := issue(&x509.Certificate{
		NotAfter: rw.Clock.Now().AddDate(10, 0, 0), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign, PermittedDNSDomainsCritical: true, PermittedDNSDomains: []string{"test"},
	}, nil, nil)
	if err != nil {
		return err
	}
	certPath, keyPath := caPaths(rw.Data)
	if err := rw.FS.MkdirAll(path.Dir(certPath), 0o700); err != nil {
		return err
	}
	if err := errors.Join(rw.FS.WriteFile(certPath, cert, 0o644), rw.FS.WriteFile(keyPath, key, 0o600)); err != nil {
		return err
	}
	return rw.Platform.TrustCA(ctx, cert)
}

// removeCAFiles apaga os dois arquivos.
func removeCAFiles(rw host.Ports) error {
	cert, key := caPaths(rw.Data)
	return errors.Join(rw.FS.Remove(cert), rw.FS.Remove(key))
}

func caMock() mock {
	return mock{
		Case: Case{
			Describe: describe(domain.KindCA, domain.RemovalTested),
			Sample:   domain.Resource{Kind: domain.KindCA, ID: "local"},
		},
		observe: func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
			certPath, _ := caPaths(ro.Data)
			cert, err := ro.FS.ReadFile(certPath)
			if errors.Is(err, fs.ErrNotExist) {
				return domain.State{}, nil
			}
			if err != nil {
				return domain.State{}, err
			}
			ok, err := ro.Platform.CATrusted(ctx, cert)
			return domain.State{Exists: ok}, err
		},
		apply: map[domain.Effect]applyFunc{
			domain.EffectCreate: createCA,
			domain.EffectDestructive: func(ctx context.Context, rw host.Ports) error {
				certPath, _ := caPaths(rw.Data)
				cert, err := rw.FS.ReadFile(certPath)
				if err != nil {
					return err
				}
				if err := rw.Platform.UntrustCA(ctx, cert); err != nil {
					return err
				}
				return removeCAFiles(rw)
			},
		},
	}
}

func siteNames() []string { return []string{siteID, "www." + siteID} }

func siteConf(p host.ReadPlatform, home string) []byte {
	cert, key := p.SitePaths(siteID)
	return fmt.Appendf(nil, "server { listen 443 ssl; server_name %s; root \"%s/app/public\"; ssl_certificate %s; ssl_certificate_key %s; }",
		strings.Join(siteNames(), " "), home, cert, key)
}

// writeWholeSite é o create e o rewrite do site: certificado assinado pela CA
// de Data/ca, .conf, nomes e travessia da raiz.
func writeWholeSite(ctx context.Context, rw host.Ports) error {
	certPath, keyPath := caPaths(rw.Data)
	ca, errCert := rw.FS.ReadFile(certPath)
	caKey, errKey := rw.FS.ReadFile(keyPath)
	if err := errors.Join(errCert, errKey); err != nil {
		return err
	}
	cert, key, err := issue(&x509.Certificate{NotAfter: rw.Clock.Now().AddDate(0, 0, 397), DNSNames: siteNames()}, ca, caKey)
	if err != nil {
		return err
	}
	for _, dir := range []string{rw.Home, rw.Home + "/app", rw.Home + "/app/public"} {
		open, err := rw.Platform.CanTraverse(ctx, dir)
		if err != nil {
			return err
		}
		if open {
			continue
		}
		if err := rw.Platform.AllowTraverse(ctx, dir); err != nil {
			return err
		}
	}
	files := host.SiteFiles{Conf: siteConf(rw.Platform, rw.Home), CertPEM: cert, KeyPEM: key}
	if err := rw.Platform.WriteSite(ctx, siteID, files); err != nil {
		return err
	}
	return rw.Platform.EditHosts(ctx, siteNames(), nil)
}

// siteCert lê o certificado do site.
func siteCert(ctx context.Context, ro host.ReadPorts) (host.SiteState, *x509.Certificate, error) {
	st, err := ro.Platform.Site(ctx, siteID)
	if err != nil {
		return st, nil, err
	}
	cert, err := parseCert(st.CertPEM)
	return st, cert, err
}

func parseCert(data []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("sem certificado")
	}
	return x509.ParseCertificate(block.Bytes)
}

// checkSite diz se o .conf é o do pedido e se o certificado vale mais 30 dias.
func checkSite(ctx context.Context, ro host.ReadPorts) error {
	st, cert, err := siteCert(ctx, ro)
	if err != nil {
		return err
	}
	if !bytes.Equal(st.Conf, siteConf(ro.Platform, ro.Home)) || cert.NotAfter.Before(ro.Clock.Now().AddDate(0, 0, 30)) {
		return errors.New("o site não está como o pedido")
	}
	return nil
}

// checkSigned diz se a CA de Data/ca assinou o certificado do site.
func checkSigned(ctx context.Context, ro host.ReadPorts) error {
	_, cert, err := siteCert(ctx, ro)
	if err != nil {
		return err
	}
	caPath, _ := caPaths(ro.Data)
	data, err := ro.FS.ReadFile(caPath)
	if err != nil {
		return err
	}
	ca, err := parseCert(data)
	if err != nil {
		return err
	}
	return cert.CheckSignatureFrom(ca)
}

func siteMock() mock {
	return mock{
		Case: Case{
			Describe: describe(domain.KindSite, domain.RemovalTested),
			Sample:   domain.Resource{Kind: domain.KindSite, ID: siteID, Spec: map[string]string{"https": "redirect"}},
			Prepare:  createCA,
			Repairs: []Repair{
				{
					Effect: domain.EffectRewrite,
					Break: func(ctx context.Context, rw host.Ports) error {
						return rw.Platform.WriteSite(ctx, siteID, host.SiteFiles{Conf: []byte("mudado à mão")})
					},
					Check: checkSite,
				},
				{
					Effect: domain.EffectRewrite,
					Break: func(_ context.Context, rw host.Ports) error {
						rw.Clock.(*Clock).Advance(380 * 24 * time.Hour)
						return nil
					},
					Check: checkSite,
				},
				// A CA trocou: o que o Break muda no que o Prepare pôs não conta.
				{Effect: domain.EffectRewrite, Break: createCA, Check: checkSigned},
			},
		},
		observe: func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
			st, err := ro.Platform.Site(ctx, siteID)
			return domain.State{Exists: st.Exists}, err
		},
		apply: map[domain.Effect]applyFunc{
			domain.EffectCreate:  writeWholeSite,
			domain.EffectRewrite: writeWholeSite,
			domain.EffectDestructive: func(ctx context.Context, rw host.Ports) error {
				if err := rw.Platform.RemoveSite(ctx, siteID); err != nil {
					return err
				}
				return rw.Platform.EditHosts(ctx, nil, siteNames())
			},
		},
	}
}

// askingCA pergunta por um comando quando o recurso não existe: antes do create
// e, de novo, depois da remoção.
func askingCA() mock {
	m := caMock()
	ask := host.Call{Argv: []string{"trust", "list"}, Limit: time.Minute}
	m.Describe = describe(domain.KindCA, domain.RemovalTested, domain.Observation{Program: "trust", Limit: time.Minute})
	m.Script.Absent = []Step{{Call: ask, Result: host.Result{Code: 1}}}
	m.observe = func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
		st, err := caMock().observe(ctx, ro)
		if err == nil && !st.Exists {
			_, err = ro.Exec.Observe(ctx, ask)
		}
		return st, err
	}
	return m
}

func TestContratoAprova(t *testing.T) {
	for name, m := range map[string]mock{
		"package": packageMock(), "redis": serviceMock("redis"), "nginx": serviceMock("nginx"),
		"ca": caMock(), "ca com comando": askingCA(), "site": siteMock(), "tool": toolMock(), "tool com pergunta": askingTool(),
	} {
		t.Run(name, func(t *testing.T) {
			if rec := m.run(t); len(rec.msgs) != 0 {
				t.Errorf("falhas = %q, quer nenhuma", rec.msgs)
			}
		})
	}
}
