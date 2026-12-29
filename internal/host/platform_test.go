package host_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

// TestPlatformMetodos prova a lista exata de métodos das duas portas de
// plataforma (ADR 0028, item 1): a de leitura não tem nenhum que aplique.
func TestPlatformMetodos(t *testing.T) {
	read := []string{"CATrusted", "CanTraverse", "Hosts", "ID", "Package", "Service", "Site", "SitePaths"}
	write := []string{
		"AllowTraverse", "EditHosts", "InstallPackage", "InstallService", "RefreshPackages",
		"RemoveService", "RemoveSite", "StartService", "TrustCA", "UntrustCA", "WriteSite",
	}
	full := slices.Concat(read, write)
	slices.Sort(full)
	readType, fullType := reflect.TypeFor[host.ReadPlatform](), reflect.TypeFor[host.Platform]()
	if got := methods(readType); !slices.Equal(got, read) {
		t.Errorf("ReadPlatform tem %q, quer %q", got, read)
	}
	if got := methods(fullType); !slices.Equal(got, full) {
		t.Errorf("Platform tem %q, quer %q", got, full)
	}
	if !fullType.Implements(readType) {
		t.Error("Platform não implementa ReadPlatform")
	}
	if readType.Implements(fullType) {
		t.Error("ReadPlatform implementa Platform")
	}
}

// TestPlatformEstados prova os campos exatos dos tipos de valor. SiteState não
// tem a chave do site: quem observa nunca a recebe.
func TestPlatformEstados(t *testing.T) {
	text, flag, data := reflect.TypeFor[string](), reflect.TypeFor[bool](), reflect.TypeFor[[]byte]()
	cases := []struct {
		typ  reflect.Type
		want map[string]reflect.Type
	}{
		{reflect.TypeFor[host.PackageState](), map[string]reflect.Type{"Installed": flag, "Version": text}},
		{reflect.TypeFor[host.ServiceState](), map[string]reflect.Type{
			"Installed": flag, "Enabled": flag, "Active": flag, "Version": text, "Candidate": text,
		}},
		{reflect.TypeFor[host.SiteState](), map[string]reflect.Type{"Exists": flag, "Conf": data, "CertPEM": data}},
		{reflect.TypeFor[host.SiteFiles](), map[string]reflect.Type{"Conf": data, "CertPEM": data, "KeyPEM": data}},
	}
	for _, tc := range cases {
		t.Run(tc.typ.Name(), func(t *testing.T) {
			if got := fields(tc.typ); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("campos = %v, quer %v", got, tc.want)
			}
		})
	}
}
