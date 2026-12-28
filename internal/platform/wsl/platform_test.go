package wsl

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func TestProbe(t *testing.T) {
	for text, want := range map[string]bool{
		"6.18.58.1-microsoft-standard-WSL2\n": true,
		"4.4.0-19041-Microsoft\n":             true,
		"6.17.0-1010-azure\n":                 false,
		"":                                    false,
	} {
		files := testkit.NewFS()
		checkErr(t, files.MkdirAll("/proc/sys/kernel", 0o755))
		checkErr(t, files.WriteFile("/proc/sys/kernel/osrelease", []byte(text), 0o444))
		if got := Probe(files); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	if Probe(testkit.NewFS()) {
		t.Error("osrelease ilegível virou WSL")
	}
}

// O container herda o kernel da Microsoft e não tem lado Windows.
func TestProbeContainer(t *testing.T) {
	for name, c := range map[string]struct {
		dirs  []string
		files map[string]string
		want  bool
	}{
		"distro":                     {[]string{"/run/WSL"}, map[string]string{"/run/systemd/container": "wsl\n"}, true},
		"distro_importada_de_imagem": {[]string{"/run/WSL"}, map[string]string{"/.dockerenv": ""}, true},
		"distro_com_todos_os_sinais": {[]string{"/run/WSL"}, map[string]string{"/.dockerenv": "", "/run/.containerenv": "", "/run/systemd/container": "outro\n"}, true},
		"sem_sinal":                  {nil, nil, true},
		"systemd_diz_wsl":            {nil, map[string]string{"/run/systemd/container": "wsl\n"}, true},
		"systemd_vazio":              {nil, map[string]string{"/run/systemd/container": "\n"}, true},
		"containerenv":               {nil, map[string]string{"/run/.containerenv": ""}, false},
		"dockerenv":                  {nil, map[string]string{"/.dockerenv": ""}, false},
		"systemd_diz_outro":          {nil, map[string]string{"/run/systemd/container": "outro\n"}, false},
		"containerenv_e_systemd_wsl": {nil, map[string]string{"/run/.containerenv": "", "/run/systemd/container": "wsl\n"}, false},
	} {
		b := newBox(t)
		b.write("/proc/sys/kernel/osrelease", "6.18.58.1-microsoft-standard-WSL2\n")
		for _, dir := range c.dirs {
			checkErr(t, b.disk.MkdirAll(dir, 0o755))
		}
		for file, text := range c.files {
			b.write(file, text)
		}
		if got := Probe(b.disk); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// both roda o caso na porta de leitura e na completa: as duas observam igual.
func both(t *testing.T, b *windowsBox, do func(t *testing.T, p host.ReadPlatform)) {
	t.Helper()
	t.Run("leitura", func(t *testing.T) { do(t, b.read()) })
	t.Run("completa", func(t *testing.T) { do(t, b.full()) })
}

func TestCATrusted(t *testing.T) {
	ctx := context.Background()
	ca, print := testCA(t)
	_, other := testCA(t)
	for _, c := range []struct {
		name    string
		linux   bool
		roots   any
		want    bool
		wantErr bool
	}{
		{"nos_dois", true, other + " " + print, true, false},
		{"so_no_linux", true, other, false, false},
		{"so_no_windows", false, print, false, false},
		{"em_nenhum", false, "", false, false},
		{"windows_nao_leu", true, nil, false, true},
		{"windows_nao_leu_e_linux_sem", false, nil, false, true},
		{"impressao_torta", true, print + " " + other[:10], false, true},
		{"minuscula", true, strings.ToLower(print), false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			if c.linux {
				checkErr(t, b.linux.TrustCA(ctx, ca))
			}
			b.answer(map[string]any{"roots": c.roots})
			both(t, b, func(t *testing.T, p host.ReadPlatform) {
				if got, err := p.CATrusted(ctx, ca); got != c.want || (err != nil) != c.wantErr {
					t.Errorf("%v %v", got, err)
				}
			})
		})
	}
	b := newBox(t)
	if yes, err := b.read().CATrusted(ctx, []byte("lixo")); yes || err == nil || len(b.calls) != 0 {
		t.Errorf("texto que não é certificado: %v %v, %d chamadas", yes, err, len(b.calls))
	}
}

type hostsCase struct {
	name    string
	block   []string // o bloco do lado Linux
	file    string   // o /etc/hosts
	windows any
	want    []string
	wantErr bool
}

func hostsCases() []hostsCase {
	two := block("a.test", "b.test")
	return []hostsCase{
		{"nos_dois", []string{"a.test", "b.test"}, "", two, []string{"a.test", "b.test"}, false},
		{"so_no_linux", []string{"a.test"}, "", "", nil, false},
		{"so_no_windows", nil, "127.0.0.1 localhost\n", two, nil, false},
		{"um_de_cada", []string{"a.test", "c.test"}, "", two, []string{"a.test"}, false},
		// O WSL refez o /etc/hosts a partir do hosts do Windows: o bloco sumiu.
		{"refeito_pelo_wsl", nil, "127.0.0.1\tlocalhost\n127.0.1.1\tpc\n\n127.0.0.1\ta.test\n127.0.0.1\tb.test\n", two,
			[]string{"a.test", "b.test"}, false},
		{"refeito_com_windows_velho", nil, "127.0.0.1\ta.test\n127.0.0.1\tb.test\n", block("b.test"), []string{"b.test"}, false},
		{"refeito_sem_o_nome", nil, "127.0.0.1\ta.test\n", two, []string{"a.test"}, false},
		{"varios_na_linha", nil, "127.0.0.1 x B.test a.test # c.test\r\n", block("a.test", "b.test", "c.test"),
			[]string{"a.test", "b.test"}, false},
		{"outro_endereco", nil, "10.0.0.1 a.test\n#127.0.0.1 b.test\n", two, nil, false},
		{"fora_do_bloco_no_windows", []string{"a.test"}, "", b64("127.0.0.1 a.test\r\n" + begin + end), nil, false},
		{"comentado_no_windows", []string{"a.test"}, "", b64(begin + "# 127.0.0.1 a.test\r\n" + end), nil, false},
		{"bom_no_marcador", []string{"a.test"}, "", b64("\xef\xbb\xbf" + begin + "127.0.0.1 a.test\r\n" + end), []string{"a.test"}, false},
		{"windows_nao_leu", []string{"a.test"}, "", nil, nil, true},
		{"windows_nao_leu_e_linux_sem", nil, "", nil, nil, true},
		{"base64_torto", []string{"a.test"}, "", "!!", nil, true},
		{"sem_fim", []string{"a.test"}, "", b64(begin + "127.0.0.1 a.test\r\n"), nil, true},
		{"fim_sem_comeco", []string{"a.test"}, "", b64("127.0.0.1 a.test\r\n" + end), nil, true},
		{"fim_antes_do_comeco", []string{"a.test"}, "", b64(end + begin + "127.0.0.1 a.test\r\n"), nil, true},
		{"dois_comecos", []string{"a.test"}, "", b64(begin + begin + "127.0.0.1 a.test\r\n" + end), nil, true},
		{"dois_blocos", []string{"a.test"}, "", b64(begin + "127.0.0.1 a.test\r\n" + end + begin + end), nil, true},
	}
}

func TestHosts(t *testing.T) {
	ctx := context.Background()
	for _, c := range hostsCases() {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			if c.block != nil {
				checkErr(t, b.linux.EditHosts(ctx, c.block, nil))
			}
			if c.file != "" {
				b.write("/etc/hosts", c.file)
			}
			b.answer(map[string]any{"hosts": c.windows})
			both(t, b, func(t *testing.T, p host.ReadPlatform) {
				if got, err := p.Hosts(ctx); !slices.Equal(got, c.want) || (err != nil) != c.wantErr {
					t.Errorf("%q %v", got, err)
				}
			})
		})
	}
}

// A gravação do /etc/hosts que parou no meio só se conserta pedindo os nomes de
// novo: até lá, nenhum está certo.
func TestHostsPelaMetade(t *testing.T) {
	b := newBox(t)
	b.write("/etc/hosts", "127.0.0.1 a.test\n")
	b.write("/etc/devstack/hosts.antes", "127.0.0.1 a.test\n10.0.0.9 nas\n")
	b.answer(map[string]any{"hosts": block("a.test")})
	if got, err := b.read().Hosts(context.Background()); err != nil || got != nil {
		t.Errorf("%q %v", got, err)
	}
}

// brokenDisk não deixa ler um arquivo.
type brokenDisk struct {
	host.ReadFS
	name string
}

func (d brokenDisk) ReadFile(name string) ([]byte, error) {
	if name == d.name {
		return nil, errors.New("sem permissão")
	}
	return d.ReadFS.ReadFile(name)
}

func TestHostsIlegivel(t *testing.T) {
	b := newBox(t)
	b.answer(map[string]any{"hosts": block("a.test")})
	disk := brokenDisk{b.disk.ReadOnly(), "/etc/hosts"}
	p := NewRead(b.linux.ReadOnly(), host.ReadPorts{FS: disk, Exec: b})
	if got, err := p.Hosts(context.Background()); err == nil {
		t.Errorf("/etc/hosts ilegível: %q", got)
	}
}

// O erro do linux sai antes de perguntar ao Windows.
func TestErroDoLinux(t *testing.T) {
	ctx, broken := context.Background(), errors.New("quebrou")
	ca, _ := testCA(t)
	b := newBox(t)
	b.linux.Fail("CATrusted", broken)
	if _, err := b.read().CATrusted(ctx, ca); !errors.Is(err, broken) {
		t.Errorf("CATrusted: %v", err)
	}
	b.linux.Fail("Hosts", broken)
	if _, err := b.read().Hosts(ctx); !errors.Is(err, broken) {
		t.Errorf("Hosts: %v", err)
	}
	if len(b.calls) != 0 {
		t.Errorf("chamou o Windows: %+v", b.calls)
	}
}

// Sem interop, o que é do Windows é erro, que o check mostra como "não
// verificado"; o que é do Linux sai normal, e nada chama o PowerShell.
func TestSemInterop(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	b := newBox(t)
	checkErr(t, b.linux.TrustCA(ctx, ca))
	checkErr(t, b.linux.InstallPackage(ctx, "acl"))
	checkErr(t, b.disk.Remove("/proc/sys/fs/binfmt_misc/WSLInterop"))
	both(t, b, func(t *testing.T, p host.ReadPlatform) {
		if yes, err := p.CATrusted(ctx, ca); yes || err == nil {
			t.Errorf("CATrusted: %v %v", yes, err)
		}
		if names, err := p.Hosts(ctx); names != nil || err == nil {
			t.Errorf("Hosts: %q %v", names, err)
		}
		if st, err := p.Package(ctx, "acl"); err != nil || !st.Installed {
			t.Errorf("Package: %+v %v", st, err)
		}
	})
	if len(b.calls) != 0 {
		t.Errorf("chamou o Windows: %+v", b.calls)
	}
}

// Quem não pede nada do Windows não paga a chamada.
func TestSoLinuxNaoChama(t *testing.T) {
	ctx := context.Background()
	b := newBox(t)
	p := b.full()
	checkErr(t, p.InstallPackage(ctx, "acl"))
	if st, err := b.linux.Package(ctx, "acl"); err != nil || !st.Installed {
		t.Errorf("o pacote não chegou ao linux: %+v %v", st, err)
	}
	for _, id := range []domain.PlatformID{p.ID(), b.read().ID()} {
		if id != domain.PlatformWSL {
			t.Errorf("ID = %q", id)
		}
	}
	if len(b.calls) != 0 {
		t.Errorf("chamou o Windows: %+v", b.calls)
	}
}

// A escrita é do M1-33: até lá recusa, sem mudar nenhum dos dois lados.
func TestEscritaAindaNao(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	b := newBox(t)
	p := b.full()
	for name, err := range map[string]error{
		"TrustCA": p.TrustCA(ctx, ca), "UntrustCA": p.UntrustCA(ctx, ca), "EditHosts": p.EditHosts(ctx, []string{"a.test"}, nil),
	} {
		if err == nil || err.Error() != "o Windows ainda não é mudado por esta versão (M1-33)" {
			t.Errorf("%s: %v", name, err)
		}
	}
	trusted, errCA := b.linux.CATrusted(ctx, ca)
	names, errHosts := b.linux.Hosts(ctx)
	if errors.Join(errCA, errHosts) != nil || trusted || len(names) != 0 || len(b.calls) != 0 {
		t.Errorf("mudou alguma coisa: %v %q %d", trusted, names, len(b.calls))
	}
	if _, writes := b.read().(host.Platform); writes {
		t.Error("a porta de leitura escreve")
	}
}
