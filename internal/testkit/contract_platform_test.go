package testkit

import (
	"context"
	"path"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

// TestContratoPortas prova que o harness preenche todas as portas das duas
// fases, sobre o mesmo host.
func TestContratoPortas(t *testing.T) {
	w, err := newWorld(FixtureCase().Sample)
	must(t, err)
	ro, rw := w.ports(nil, NewExec(nil))
	if ro.FS == nil || ro.Exec == nil || rw.FS == nil || rw.Exec == nil || rw.Platform == nil || rw.Clock == nil {
		t.Fatalf("porta vazia: %+v %+v", ro, rw)
	}
	must(t, rw.Platform.InstallPackage(context.Background(), "acl"))
	if st, err := ro.Platform.Package(context.Background(), "acl"); err != nil || !st.Installed {
		t.Errorf("a leitura não vê o que a escrita fez: %+v, %v", st, err)
	}
	if ro.Clock == nil || !ro.Clock.Now().Equal(rw.Clock.Now()) || ro.Clock.Now().IsZero() {
		t.Error("as duas fases não têm o mesmo relógio")
	}
	if ro.Data != rw.Data || ro.Home != rw.Home || !path.IsAbs(ro.Data) || !path.IsAbs(ro.Home) {
		t.Errorf("pastas = %q %q, %q %q", ro.Data, rw.Data, ro.Home, rw.Home)
	}
	if _, err := ro.FS.Stat(ro.Home); err != nil {
		t.Errorf("a pasta pessoal não existe: %v", err)
	}
}

// TestPortaDeLeituraEscapa prova que checkPorts acusa cada porta de leitura que
// vira a completa por conversão.
func TestPortaDeLeituraEscapa(t *testing.T) {
	w, err := newWorld(FixtureCase().Sample)
	must(t, err)
	ro, _ := w.ports(nil, NewExec(nil))
	if rec := (&recTB{TB: t}); !checkPorts(rec, ro) || len(rec.msgs) != 0 {
		t.Errorf("as portas do harness foram recusadas: %q", rec.msgs)
	}
	// O fake completo cabe na porta de leitura: é o engano que se quer pegar.
	platform, files := ro, ro
	platform.Platform = w.platform
	files.FS = w.fs
	for want, bad := range map[string]host.ReadPorts{
		"ReadPlatform implementa host.Platform": platform,
		"ReadOnly implementa host.FS":           files,
	} {
		rec := &recTB{TB: t}
		if checkPorts(rec, bad) || !rec.failed(want) {
			t.Errorf("falhas = %q, sem %q", rec.msgs, want)
		}
	}
}
