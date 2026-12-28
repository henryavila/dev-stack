package linux

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io/fs"
	"maps"
	"math/big"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// box obedece aos comandos sobre o disco de mentira, para o teste olhar o
// estado que cada passo deixa. O nginx dele recusa o .conf com "ruim" e o que
// cita um par que falta ou não casa.
type box struct {
	t       *testing.T
	disk    *testkit.FS
	clock   *testkit.Clock
	calls   []string // sem o env
	hook    func(n int, c host.Call) (skip bool, err error)
	after   func(n int)
	down    bool              // o nginx está parado
	port    string            // o que o ss responde
	tested  bool              // o nginx -t aprovou o disco como está
	serving map[string]string // o que o nginx carregou
	acl     string
	stat    map[string]string // o que o stat diz de um caminho, fora do normal
	dead    bool              // o processo morreu: nada mais que ele peça acontece
}

func newBox(t *testing.T) (*platform, *box) {
	t.Helper()
	b := &box{t: t, disk: testkit.NewFS(), clock: testkit.NewClock(time.Now()), acl: "user::rwx\ngroup::---\nother::---\n"}
	withDirs(t, b.disk, enabledDir, "/etc/ssl/certs", "/proc/self")
	checkErr(t, b.disk.WriteFile(mountsFile, []byte("85 69 8:48 / / rw - ext4 /dev/sdd rw\n"), 0o444))
	return b.platform(), b
}

// platform é um processo novo sobre o mesmo disco.
func (b *box) platform() *platform {
	return newPlatform(host.Ports{FS: guardFS{b}, Exec: b, Clock: b.clock, Data: testData})
}

// guardFS é o disco visto pelo processo, que nunca lê uma chave.
type guardFS struct{ b *box }

var errDead = errors.New("o processo morreu")

func (g guardFS) alive() error {
	if g.b.dead {
		return errDead
	}
	return nil
}

func (g guardFS) Stat(name string) (fs.FileInfo, error) {
	info, err := g.b.disk.Stat(name)
	return info, cmp.Or(g.alive(), err)
}

func (g guardFS) Lstat(name string) (fs.FileInfo, error) {
	info, err := g.b.disk.Lstat(name)
	return info, cmp.Or(g.alive(), err)
}

func (g guardFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := g.b.disk.ReadDir(name)
	return entries, cmp.Or(g.alive(), err)
}

func (g guardFS) ReadFile(name string) ([]byte, error) {
	if strings.HasSuffix(name, ".key") {
		g.b.t.Errorf("leu a chave %s", name)
	}
	data, err := g.b.disk.ReadFile(name)
	return data, cmp.Or(g.alive(), err)
}

func (g guardFS) WriteFile(name string, data []byte, mode fs.FileMode) error {
	if g.b.dead {
		return errDead
	}
	return g.b.disk.WriteFile(name, data, mode)
}

func (g guardFS) Remove(name string) error {
	if g.b.dead {
		return errDead
	}
	return g.b.disk.Remove(name)
}

func (g guardFS) MkdirAll(name string, mode fs.FileMode) error {
	if g.b.dead {
		return errDead
	}
	return g.b.disk.MkdirAll(name, mode)
}

func (b *box) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if b.dead {
		return host.Result{}, errDead
	}
	if err := ctx.Err(); err != nil {
		return host.Result{}, err
	}
	if c.Limit <= 0 || c.Stdin != nil {
		b.t.Errorf("chamada = %+v", c)
	}
	argv := c.Argv
	if c.Root {
		argv = argv[2:]
	}
	n := len(b.calls)
	b.calls = append(b.calls, strings.Join(argv, " "))
	if b.hook != nil {
		if skip, err := b.hook(n, c); skip || err != nil {
			return host.Result{Code: 1, Stderr: []byte("falhou")}, err
		}
	}
	res := b.obey(argv, c.Root)
	if b.after != nil {
		b.after(n)
	}
	return res, ctx.Err() // o real só volta do cancelamento com o comando feito
}

func (b *box) read(name string) string {
	data, err := b.disk.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		b.t.Fatal(err)
	}
	return string(data)
}

func (b *box) has(name string) bool { _, err := b.disk.Stat(name); return err == nil }

func (b *box) obey(argv []string, asRoot bool) host.Result {
	last := argv[len(argv)-1]
	from := argv[max(0, len(argv)-2)]
	said := func(s string) host.Result { return host.Result{Stdout: []byte(s)} }
	if !asRoot {
		switch argv[0] {
		case "systemctl":
			state := "active"
			if b.down {
				state = "inactive"
			}
			return said("LoadState=loaded\nUnitFileState=enabled\nActiveState=" + state + "\n")
		case "getfacl":
			return said(b.acl)
		}
		b.t.Errorf("%q sem root", argv)
	}
	switch line := strings.Join(argv, " "); argv[0] {
	case "ss":
		return said(b.port)
	case "stat":
		return said(b.statAll(argv[4:]))
	case "sha256sum":
		sum := sha256.Sum256([]byte(b.read(last)))
		return said(hex.EncodeToString(sum[:]) + "  " + last + "\n")
	case "nginx":
		if why := b.broken(); why != "" {
			return host.Result{Code: 1, Stderr: []byte("nginx: [emerg] " + why + "\n")}
		}
		b.tested = true
	case "systemctl":
		if line != "systemctl reload nginx" || !b.tested {
			b.t.Errorf("%q com o disco aprovado = %v", line, b.tested)
		}
		b.serving = b.sites()
	case "setfacl":
		b.acl += "user:www-data:--x\nmask::--x\n"
	case "update-ca-certificates":
		checkErr(b.t, b.disk.WriteFile(caBundle, []byte(b.read(caFile)), 0o644))
	default:
		b.tested = false
		b.change(argv, from, last)
	}
	return host.Result{}
}

func modeOf(t *testing.T, octal string) fs.FileMode {
	t.Helper()
	mode, err := strconv.ParseUint(octal, 8, 32)
	checkErr(t, err)
	return fs.FileMode(mode)
}

// change obedece aos comandos que mexem em arquivo.
func (b *box) change(argv []string, from, last string) {
	put := func(data string, mode fs.FileMode) { checkErr(b.t, b.disk.WriteFile(last, []byte(data), mode)) }
	switch {
	case argv[0] == "install" && argv[1] == "-d":
		checkErr(b.t, b.disk.MkdirAll(last, 0o755))
	case argv[0] == "install":
		put(b.read(from), modeOf(b.t, argv[2]))
	case argv[0] == "touch":
		put("", 0o644)
	case argv[0] == "cp": // por cima, o modo do destino fica
		info, err := b.disk.Stat(last)
		checkErr(b.t, err)
		put(b.read(from), info.Mode())
	case argv[0] == "mv":
		info, err := b.disk.Stat(from)
		checkErr(b.t, err)
		put(b.read(from), info.Mode())
		checkErr(b.t, b.disk.Remove(from))
	case argv[0] == "rm":
		for _, name := range argv[3:] {
			if b.has(name) {
				checkErr(b.t, b.disk.Remove(name))
			}
		}
	default:
		b.t.Errorf("comando desconhecido: %q", argv)
	}
}

// sites é o que o nginx carregaria: cada .conf com o par que ele cita.
func (b *box) sites() map[string]string {
	out := map[string]string{}
	entries, err := b.disk.ReadDir(enabledDir)
	checkErr(b.t, err)
	for _, e := range entries {
		out[e.Name()] = b.read(enabledDir + "/" + e.Name())
	}
	return out
}

// broken diz por que o nginx não subiria com o que está no disco.
func (b *box) broken() string {
	for name, conf := range b.sites() {
		if strings.Contains(conf, "ruim") {
			return "diretiva ruim em " + name
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, "zz-devstack-"), ".conf")
		cert, key := b.platform().SitePaths(id)
		if strings.Contains(conf, "ssl") && !pairs(b.read(cert), b.read(key)) {
			return "o par não casa em " + name
		}
	}
	return ""
}

func (b *box) statAll(names []string) string {
	var out string
	for _, name := range names {
		line := "regular file:644:0"
		switch data, err := b.disk.ReadFile(name); {
		case b.stat[name] != "":
			line = b.stat[name]
		case name == newDir:
			line = "directory:700:0"
		case err != nil:
			line = "directory:755:0"
		case len(data) == 0:
			line = "regular empty file:644:0"
		}
		out += line + "\n"
	}
	return out
}

func pairs(cert, key string) bool {
	_, err := checkFiles(host.SiteFiles{Conf: siteConf("x"), CertPEM: []byte(cert), KeyPEM: []byte(key)})
	return cert != "" && err == nil
}

// tree é o disco inteiro, menos as pastas.
func (b *box) tree() map[string]string {
	out := map[string]string{}
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := b.disk.ReadDir(dir)
		checkErr(b.t, err)
		for _, e := range entries {
			if name := path.Join(dir, e.Name()); e.IsDir() {
				walk(name)
			} else {
				info, err := e.Info()
				checkErr(b.t, err)
				out[name] = info.Mode().String() + " " + b.read(name)
			}
		}
	}
	walk("/")
	return out
}

func sameTree(a, b map[string]string) bool { return maps.Equal(a, b) }

// ran filtra os comandos pelo nome do programa.
func (b *box) ran(program string) []string {
	return slices.DeleteFunc(slices.Clone(b.calls), func(c string) bool { return !strings.HasPrefix(c+" ", program+" ") })
}

// dies roda do e mata o processo logo depois do comando n: dali em diante nem a
// limpeza dele acontece. Diz se ele morreu.
func (b *box) dies(n int, do func(*platform) error) (died bool) {
	b.calls = nil
	b.after = func(i int) { b.dead = i == n }
	err := do(b.platform())
	died, b.dead, b.after = b.dead, false, nil
	if !died {
		checkErr(b.t, err)
	}
	return died
}

// testPair gera um certificado autoassinado e a chave dele.
func testPair(t *testing.T) (cert, key []byte) { return testCert(t, 0, false) }

// testCA gera uma CA.
func testCA(t *testing.T) (cert, key []byte) { return testCert(t, x509.KeyUsageCertSign, true) }

func testCert(t *testing.T, usage x509.KeyUsage, isCA bool) (cert, key []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	checkErr(t, err)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: usage, IsCA: isCA, BasicConstraintsValid: isCA}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	checkErr(t, err)
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	checkErr(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: pemCert, Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}
