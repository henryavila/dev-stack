package wsl

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	mountC   = `C:\134 /mnt/c 9p rw,noatime,aname=drvfs;path=C:\;uid=1000;symlinkroot=/mnt/,cache=0x5,trans=fd 0 0` + "\n"
	begin    = "# devstack:begin\r\n"
	end      = "# devstack:end\r\n"
	binfmtOn = "enabled\ninterpreter /init\nflags: PF\noffset 0\nmagic 4d5a\n"
)

func checkErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// windowsBox é um WSL de mentira: o disco, o linux do testkit e o que o
// powershell.exe responde.
type windowsBox struct {
	t     *testing.T
	disk  *testkit.FS
	linux *testkit.Platform
	calls []host.Call
	res   host.Result
	err   error
}

func newBox(t *testing.T) *windowsBox {
	t.Helper()
	b := &windowsBox{t: t, disk: testkit.NewFS(), linux: testkit.NewPlatform(domain.PlatformLinux)}
	b.write("/proc/mounts", mountC)
	b.write("/proc/sys/fs/binfmt_misc/WSLInterop", binfmtOn)
	b.write("/mnt/c"+shellPath, "MZ")
	checkErr(t, b.disk.MkdirAll("/run/systemd/system", 0o755))
	b.answer(nil)
	return b
}

func (b *windowsBox) write(name, text string) {
	b.t.Helper()
	checkErr(b.t, b.disk.MkdirAll(path.Dir(name), 0o755))
	checkErr(b.t, b.disk.WriteFile(name, []byte(text), 0o644))
}

// keeper põe na distro o que o keep.sh deixaria; o valor zero não põe nada.
func (b *windowsBox) keeper(k keeper) {
	b.t.Helper()
	for name, text := range map[string]string{unitFile: k.unit, unitLink: k.link, restoreFile: k.restore, savedFile: k.block} {
		if err := b.disk.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			b.t.Fatal(err)
		}
		if text != "" {
			b.write(name, text)
		}
	}
}

// answer é a resposta do read.ps1 com os campos trocados; nil no valor é o que o
// Windows não deixou ler.
func (b *windowsBox) answer(change map[string]any) {
	b.t.Helper()
	doc := map[string]any{"now": "2026-12-28T12:00:00Z", "sid": "S-1-5-21-1-2-3-1001", "sync": "", "status": "",
		"setup": "", "ca": "", "roots": "", "hosts": ""}
	for k, v := range change {
		doc[k] = v
	}
	text, err := json.Marshal(doc)
	checkErr(b.t, err)
	b.res = host.Result{Stdout: []byte("\n" + marker + string(text) + "\r\n")}
}

func (b *windowsBox) Run(ctx context.Context, c host.Call) (host.Result, error) {
	b.calls = append(b.calls, c)
	if err := ctx.Err(); err != nil {
		return host.Result{}, err
	}
	return b.res, b.err
}

func (b *windowsBox) Observe(ctx context.Context, c host.Call) (host.Result, error) {
	return b.Run(ctx, c)
}

func (b *windowsBox) read() host.ReadPlatform {
	return NewRead(b.linux.ReadOnly(), host.ReadPorts{FS: b.disk.ReadOnly(), Exec: b})
}

func (b *windowsBox) full() host.Platform {
	return New(b.linux, host.Ports{FS: b.disk, Exec: b})
}

func b64(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }

func block(names ...string) string {
	out := begin
	for _, n := range names {
		out += "127.0.0.1 " + n + "\r\n"
	}
	return b64(out + end)
}

// testCA gera uma CA e a impressão dela, como o read.ps1 a escreve.
func testCA(t *testing.T) (cert []byte, print string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	checkErr(t, err)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageCertSign, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	checkErr(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		strings.ToUpper(fmt.Sprintf("%x", sha256.Sum256(der)))
}
