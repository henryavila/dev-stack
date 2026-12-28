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

// checkSite diz se o .conf é o do pedido e se o certificado vale mais 30 dias.
func checkSite(ctx context.Context, ro host.ReadPorts) error {
	st, err := ro.Platform.Site(ctx, siteID)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(st.CertPEM)
	if block == nil {
		return errors.New("site sem certificado")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	if !bytes.Equal(st.Conf, siteConf(ro.Platform, ro.Home)) || cert.NotAfter.Before(ro.Clock.Now().AddDate(0, 0, 30)) {
		return errors.New("o site não está como o pedido")
	}
	return nil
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

const miseBlock = "# devstack:begin mise\neval\n# devstack:end mise\n"

func miseCall(args ...string) host.Call {
	return host.Call{Argv: append([]string{"mise"}, args...), Limit: time.Minute}
}

func curlCall() host.Call {
	return host.Call{Argv: []string{"curl", "-fsSL", "--proto", "=https", "https://exemplo.test/mise"}, Limit: time.Minute}
}

// installNode é o create e o rewrite do tool: o runtime e a ativação.
func installNode(ctx context.Context, rw host.Ports) error {
	res, err := rw.Exec.Run(ctx, miseCall("install", "node@22"))
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return fmt.Errorf("mise install: código %d", res.Code)
	}
	return rw.FS.WriteFile(rw.Home+"/.bashrc", []byte(miseBlock), 0o644)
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
				Break:  func(_ context.Context, rw host.Ports) error { return rw.FS.Remove(rw.Home + "/.bashrc") },
				Check: func(_ context.Context, ro host.ReadPorts) error {
					_, err := ro.FS.ReadFile(ro.Home + "/.bashrc")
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
				res, err := rw.Exec.Run(ctx, curlCall())
				if err != nil {
					return err
				}
				if err := putFile(rw.FS, rw.Data+"/bin/mise", res.Stdout); err != nil {
					return err
				}
				return installNode(ctx, rw)
			},
		},
	}
}

func TestContratoAprova(t *testing.T) {
	for name, m := range map[string]mock{
		"package": packageMock(), "redis": serviceMock("redis"), "nginx": serviceMock("nginx"),
		"ca": caMock(), "site": siteMock(), "tool": toolMock(),
	} {
		t.Run(name, func(t *testing.T) {
			if rec := m.run(t); len(rec.msgs) != 0 {
				t.Errorf("falhas = %q, quer nenhuma", rec.msgs)
			}
		})
	}
}
