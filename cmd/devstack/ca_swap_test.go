package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/platform/wsl"
	"github.com/henryavila/dev-stack/internal/provider/ca"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// expiredCA é um par vencido, em PEM.
func expiredCA(t *testing.T) (cert, key []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(3), NotBefore: now.AddDate(-10, 0, 0), NotAfter: now.AddDate(0, 0, -1),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, errCert := x509.CreateCertificate(rand.Reader, tmpl, tmpl, priv.Public(), priv)
	keyDER, errKey := x509.MarshalPKCS8PrivateKey(priv)
	if err := errors.Join(errCert, errKey); err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

// A troca da CA vencida é um pedido de administrador só, com o powershell.exe
// falso: a anterior sai dos dois lados junto com a entrada da nova.
func TestTrocaDaCANoWindows(t *testing.T) {
	w := newWindowsInstall(t)
	w.site(t, "app", "a.test")
	if code, items, _ := w.install(t); code != domain.ExitOK {
		t.Fatalf("primeiro install: %d %v", code, items)
	}
	// A que está no disco, no Linux e no Windows passa a ser uma vencida.
	old, oldKey := expiredCA(t)
	block, _ := pem.Decode(old)
	files := map[string]string{
		filepath.Join(w.root, "data", "devstack", "ca", "ca.crt"): string(old),
		filepath.Join(w.root, "data", "devstack", "ca", "ca.key"): string(oldKey),
		filepath.Join(w.win.root, "roots"):                        fmt.Sprintf("%X", sha256.Sum256(block.Bytes)),
		filepath.Join(w.win.root, "ca"):                           sha1Of(block.Bytes),
	}
	for name, text := range files {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if err := w.linux.TrustCA(ctx, old); err != nil {
		t.Fatal(err)
	}

	code, items, calls := w.install(t)
	asked := slices.DeleteFunc(slices.Clone(calls), func(c string) bool { return !strings.HasPrefix(c, "administrador") })
	if code != domain.ExitOK || !slices.Equal(asked, []string{"administrador-install"}) {
		t.Errorf("código %d, chamadas %q, quer um administrador-install só\n%v", code, calls, items["ca/local"])
	}
	fresh, err := os.ReadFile(filepath.Join(w.root, "data", "devstack", "ca", "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ = pem.Decode(fresh)
	roots, err := os.ReadFile(filepath.Join(w.win.root, "roots"))
	if want := fmt.Sprintf("%X", sha256.Sum256(block.Bytes)); err != nil || string(roots) != want {
		t.Errorf("o Windows confia em %q (%v), quer só em %q", roots, err, want)
	}
	yes, errNew := w.linux.CATrusted(ctx, fresh)
	still, errOld := w.linux.CATrusted(ctx, old)
	if err := errors.Join(errNew, errOld); err != nil || !yes || still {
		t.Errorf("Linux: nova %v, velha %v, %v", yes, still, err)
	}
}

func sha1Of(der []byte) string { return fmt.Sprintf("%X", sha1.Sum(der)) }

// swapHost é um WSL em memória, com um devstack novo a cada comando.
type swapHost struct {
	t     *testing.T
	fs    *testkit.FS
	linux *testkit.Platform
	clock *testkit.Clock
	fate  string   // o que acontece com o pedido de administrador
	asked []string // os modos pedidos

	pending      host.Call // o pedido que passou do prazo
	linuxChanged []string  // o que mudou no Linux
}

const (
	swapData  = "/casa/devstack"
	refuses   = "recusa"
	tooSlow   = "passa do prazo"
	diesMid   = "morre entre pôr a nova e tirar a velha"
	stranger  = "ESTRANHA"
	swapCert  = swapData + "/ca/ca.crt"
	swapKey   = swapData + "/ca/ca.key"
	windowsCA = windowsState + "/cas"
)

func newSwapHost(t *testing.T) *swapHost {
	t.Helper()
	h := &swapHost{t: t, fs: testkit.NewFS(), linux: testkit.NewPlatform(domain.PlatformLinux), clock: testkit.NewClock(time.Now())}
	alien := fmt.Sprintf("%X", sha256.Sum256([]byte(stranger))) + foreignCA
	for name, text := range map[string]string{
		"/proc/mounts": `C:\134 /mnt/c 9p rw,aname=drvfs 0 0` + "\n", "/proc/sys/fs/binfmt_misc/WSLInterop": "enabled\n",
		"/mnt/c/" + shellDir + "/powershell.exe": "", "/proc/self/stat": "1 (x) S 1 1 1 5 1\n",
		windowsState + "/sync": "", windowsState + "/nomes/a.test": "", windowsCA + "/" + alien: "",
	} {
		h.ok(errors.Join(h.fs.MkdirAll(path.Dir(name), 0o755), h.fs.WriteFile(name, []byte(text), 0o644)))
	}
	return h
}

func (h *swapHost) ok(err error) {
	h.t.Helper()
	if err != nil {
		h.t.Fatal(err)
	}
}

// Run é o powershell.exe, com a sorte do pedido de administrador.
func (h *swapHost) Run(ctx context.Context, c host.Call) (host.Result, error) {
	in := map[string]string{}
	for line := range strings.Lines(string(c.Stdin)) {
		name, text, _ := strings.Cut(strings.TrimSpace(line), " ")
		value, err := base64.StdEncoding.DecodeString(text)
		h.ok(err)
		in[name] = string(value)
	}
	if line := in["line"]; line != "" {
		mode := "install"
		if strings.Contains(line, " 'untrust' ") {
			mode = "untrust"
		}
		h.asked = append(h.asked, mode)
		switch h.fate {
		case refuses:
			return host.Result{Code: 3}, nil
		case tooSlow:
			h.pending = c
			return host.Result{Code: 4}, nil
		case diesMid:
			der := []byte(in["ca"])
			h.ok(h.fs.WriteFile(windowsCA+"/"+fmt.Sprintf("%X", sha256.Sum256(der))+"-"+sha1Of(der), nil, 0o600))
			return host.Result{}, errors.New("a janela elevada morreu")
		}
	}
	return diskWindowsWriter{h.fs}.Run(ctx, c)
}

func (h *swapHost) apply(e domain.Effect) error {
	rw := host.Ports{FS: h.fs, Clock: h.clock, Data: swapData, Platform: wsl.New(linuxSpy{h.linux, &h.linuxChanged}, host.Ports{FS: h.fs, Exec: h})}
	return ca.NewApplier(rw).Apply(context.Background(), domain.Action{Effect: e, Resource: domain.Resource{Kind: domain.KindCA, ID: "local"}})
}

func (h *swapHost) exists() bool {
	h.t.Helper()
	ro := host.ReadPorts{FS: h.fs.ReadOnly(), Clock: h.clock, Data: swapData,
		Platform: wsl.NewRead(h.linux.ReadOnly(), host.ReadPorts{FS: h.fs.ReadOnly(), Exec: diskWindows{h.fs}})}
	st, err := ca.NewObserver(ro).Observe(context.Background(), domain.Resource{Kind: domain.KindCA, ID: "local"})
	h.ok(err)
	return st.Exists
}

// trusted confere as CAs do devstack no Windows e se o Linux confia nelas; a
// estranha tem de estar lá sempre.
func (h *swapHost) trusted(what string, want ...[]byte) {
	h.t.Helper()
	entries, err := h.fs.ReadDir(windowsCA)
	h.ok(err)
	var got, names []string
	alien := false
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), foreignCA) {
			alien = true
			continue
		}
		got = append(got, e.Name())
	}
	for _, cert := range want {
		block, _ := pem.Decode(cert)
		names = append(names, fmt.Sprintf("%X", sha256.Sum256(block.Bytes))+"-"+sha1Of(block.Bytes))
		if yes, err := h.linux.CATrusted(context.Background(), cert); err != nil || !yes {
			h.t.Errorf("%s: o Linux não confia na CA (%v)", what, err)
		}
	}
	slices.Sort(names)
	if !slices.Equal(got, names) || !alien {
		h.t.Errorf("%s: Windows com %q, quer %q; a estranha está lá: %v", what, got, names, alien)
	}
}

// finish repete o create como a pessoa: a elevação que morreu no meio pede dois,
// um para tirar todas as CAs e um para pôr a nova.
func (h *swapHost) finish() {
	h.t.Helper()
	err := h.apply(domain.EffectCreate)
	if errors.Is(err, domain.ErrNeedsUser) {
		err = h.apply(domain.EffectCreate)
	}
	h.ok(err)
	if !h.exists() {
		h.t.Error("a CA não ficou pronta")
	}
}

func (h *swapHost) read(name string) []byte {
	h.t.Helper()
	text, err := h.fs.ReadFile(name)
	h.ok(err)
	return text
}

// A troca que parou no Windows, por recusa ou no meio da elevação, termina no
// create seguinte e se desfaz na remoção: nenhum dos lados fica com uma CA cuja
// chave se foi, e a que não é do devstack fica.
func TestTrocaDaCAInterrompidaNoWindows(t *testing.T) {
	for _, c := range []struct {
		name  string
		fate  string
		spoil func(h *swapHost)
		first string // o que a remoção logo depois diz; "" é que ela tira tudo
	}{
		{"recusada", refuses, func(h *swapHost) { h.clock.Advance(3650 * 24 * time.Hour) }, ""},
		{"vencida", refuses, func(h *swapHost) { h.clock.Advance(4000 * 24 * time.Hour) }, ""},
		{"sem a chave", refuses, func(h *swapHost) { h.ok(h.fs.Remove(swapKey)) }, ""},
		{"morta no meio", diesMid, func(h *swapHost) { h.clock.Advance(3650 * 24 * time.Hour) }, ""},
		{"sem o certificado", refuses, func(h *swapHost) { h.ok(h.fs.Remove(swapCert)) }, "rode devstack install"},
	} {
		stopped := func(t *testing.T) *swapHost {
			h := newSwapHost(t)
			h.ok(h.apply(domain.EffectCreate))
			c.spoil(h)
			h.fate = c.fate
			if err := h.apply(domain.EffectCreate); err == nil || h.exists() {
				t.Fatalf("a troca não parou: %v", err)
			}
			h.fate = ""
			return h
		}
		t.Run(c.name+"/create", func(t *testing.T) {
			h := stopped(t)
			h.finish()
			h.trusted("depois do create", h.read(swapCert))
		})
		t.Run(c.name+"/remocao", func(t *testing.T) {
			h := stopped(t)
			err := h.apply(domain.EffectDestructive)
			if c.first != "" {
				if err == nil || !strings.Contains(err.Error(), c.first) {
					t.Fatalf("remoção = %v, quer %q", err, c.first)
				}
				h.finish()
				err = h.apply(domain.EffectDestructive)
			}
			h.ok(err)
			h.trusted("depois da remoção")
			if _, err := h.fs.Stat(swapData + "/ca"); err == nil {
				t.Error("sobrou a pasta da CA")
			}
		})
	}
}

// Duas trocas seguidas que param deixam um lado com cada CA: a remoção tira as
// duas, também a do meio, que só o Linux conheceu.
func TestDuasTrocasInterrompidas(t *testing.T) {
	h := newSwapHost(t)
	h.ok(h.apply(domain.EffectCreate))
	h.fate = refuses
	for range 2 {
		h.ok(h.fs.Remove(swapKey))
		if err := h.apply(domain.EffectCreate); !errors.Is(err, domain.ErrNeedsUser) {
			t.Fatalf("create = %v", err)
		}
	}
	h.fate = ""
	h.asked = nil
	h.ok(h.apply(domain.EffectDestructive))
	h.trusted("depois da remoção")
	if !slices.Equal(h.asked, []string{"untrust"}) {
		t.Errorf("pedidos = %q", h.asked)
	}
}
