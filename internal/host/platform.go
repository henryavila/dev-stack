package host

import (
	"context"

	"github.com/henryavila/dev-stack/internal/domain"
)

// ReadPlatform observa a plataforma. É o que check e prod recebem (ADR 0028,
// item 1). Ausência é o valor zero com erro nulo; erro é não ter conseguido
// ver.
type ReadPlatform interface {
	ID() domain.PlatformID
	Package(ctx context.Context, name string) (PackageState, error)
	// Service aceita só os ids que o adaptador conhece; outro é erro.
	Service(ctx context.Context, id string) (ServiceState, error)
	Site(ctx context.Context, id string) (SiteState, error) // o id é o domínio
	// SitePaths diz onde WriteSite grava o certificado e a chave: o provider os
	// cita no .conf sem conhecer caminho do sistema.
	SitePaths(id string) (cert, key string)
	CATrusted(ctx context.Context, certPEM []byte) (bool, error)
	// Hosts devolve só os nomes do bloco do devstack.
	Hosts(ctx context.Context) ([]string, error)
	// CanTraverse diz se o servidor web atravessa a pasta.
	CanTraverse(ctx context.Context, dir string) (bool, error)
}

// Platform observa e aplica. Só o Apply a recebe.
type Platform interface {
	ReadPlatform
	// RefreshPackages atualiza as listas de pacotes, no máximo uma vez por
	// execução: a mesma vez do InstallPackage. Sem elas, a Candidate vem vazia.
	RefreshPackages(ctx context.Context) error
	InstallPackage(ctx context.Context, name string) error
	// InstallService instala, habilita e sobe.
	InstallService(ctx context.Context, id string) error
	// StartService habilita e sobe o que já está instalado.
	StartService(ctx context.Context, id string) error
	// RemoveService para e desabilita; não desinstala.
	RemoveService(ctx context.Context, id string) error
	WriteSite(ctx context.Context, id string, f SiteFiles) error
	RemoveSite(ctx context.Context, id string) error
	TrustCA(ctx context.Context, certPEM []byte) error
	UntrustCA(ctx context.Context, certPEM []byte) error
	// EditHosts soma add e tira remove do bloco do devstack. A união com o que
	// já está no bloco é do adaptador.
	EditHosts(ctx context.Context, add, remove []string) error
	AllowTraverse(ctx context.Context, dir string) error
}

// PackageState é o estado de um pacote do sistema.
type PackageState struct {
	Installed bool
	Version   string
}

// ServiceState é o estado de um serviço do sistema.
type ServiceState struct {
	Installed, Enabled, Active bool
	Version                    string // a instalada
	Candidate                  string // a que seria instalada
}

// SiteState é o que se observa de um site; a chave nunca é lida.
type SiteState struct {
	Exists        bool
	Conf, CertPEM []byte
}

// SiteFiles são os arquivos que WriteSite grava. KeyPEM é segredo: não vai a
// log, erro nem saída (ADR 0004).
type SiteFiles struct {
	Conf, CertPEM, KeyPEM []byte
}
