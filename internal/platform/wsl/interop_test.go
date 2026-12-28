package wsl

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

func TestDrives(t *testing.T) {
	const ext4 = "/dev/sdd / ext4 rw,relatime 0 0\n"
	for name, c := range map[string]struct {
		mounts string
		want   []string
	}{
		"9p":            {ext4 + mountC, []string{"/mnt/c"}},
		"drvfs":         {`C: /mnt/c drvfs rw,noatime,uid=1000 0 0` + "\n", []string{"/mnt/c"}},
		"outra_pasta":   {`C:\134 /disco\040do\040windows 9p rw,aname=drvfs;path=C:\ 0 0` + "\n", []string{"/disco do windows"}},
		"c_primeiro":    {`E:\134 /mnt/e 9p rw,aname=drvfs;path=E:\ 0 0` + "\n" + mountC, []string{"/mnt/c", "/mnt/e"}},
		"ausente":       {ext4, nil},
		"vazio":         {"", nil},
		"9p_de_outro":   {`C:\134 /mnt/c 9p rw,aname=drvfsx,trans=fd 0 0` + "\n", nil},
		"9p_sem_aname":  {`C:\134 /mnt/c 9p rw,trans=fd 0 0` + "\n", nil},
		"outro_tipo":    {`C:\134 /mnt/c fuse.x rw,aname=drvfs 0 0` + "\n", nil},
		"rede":          {`\134\134servidor\134pasta /mnt/r drvfs rw 0 0` + "\n", nil},
		"pasta_do_disk": {`C:\134Users /mnt/u drvfs rw 0 0` + "\n", nil},
		"nao_e_letra":   {"disco: /mnt/x drvfs rw 0 0\n", nil},
		"linha_curta":   {"C: /mnt/c drvfs\n", nil},
	} {
		if got := drives(c.mounts); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, quer %q", name, got, c.want)
		}
	}
}

func TestEncodeCommand(t *testing.T) {
	const text = "'\u00e9 \U0001f600'"
	raw, err := base64.StdEncoding.DecodeString(encodeCommand(text))
	checkErr(t, err)
	if want := "'\x00\xe9\x00 \x00\x3d\xd8\x00\xde'\x00"; string(raw) != want {
		t.Errorf("%q, quer %q", raw, want)
	}
}

// A chamada sai pelo caminho dentro da montagem, da pasta dela, e cabe na
// declaração, que só deixa passar este script.
func TestChamadaDeLeitura(t *testing.T) {
	b := newBox(t)
	b.write("/proc/mounts", `C:\134 /disco\040c 9p rw,aname=drvfs;path=C:\ 0 0`+"\n")
	b.write("/disco c"+shellPath, "MZ")
	_, err := b.read().Hosts(context.Background())
	checkErr(t, err)
	if len(b.calls) != 1 {
		t.Fatalf("%d chamadas", len(b.calls))
	}
	c := b.calls[0]
	if c.Argv[0] != "/disco c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe" || c.Dir != "/disco c" || c.Root {
		t.Errorf("%q em %q, root %v", c.Argv[0], c.Dir, c.Root)
	}
	argv := append([]string{"powershell.exe"}, c.Argv[1:]...)
	if limit, ok := domain.Match(Observations(), argv); !ok || c.Limit <= 0 || c.Limit > limit {
		t.Errorf("fora da declaração: %v %v, limite %v", limit, ok, c.Limit)
	}
	argv[len(argv)-1] = encodeCommand("outro")
	if _, ok := domain.Match(Observations(), argv); ok {
		t.Error("a declaração aceita outro script")
	}
	if n := len(strings.Join(c.Argv, " ")); n > 32000 { // o CreateProcess aceita 32.767
		t.Errorf("a linha tem %d caracteres", n)
	}
}

func TestInterop(t *testing.T) {
	const binfmt = "/proc/sys/fs/binfmt_misc/WSLInterop"
	for name, c := range map[string]struct {
		change func(b *windowsBox)
		calls  int
		works  bool
	}{
		"tudo_certo":     {func(*windowsBox) {}, 1, true},
		"registro_tarde": {func(b *windowsBox) { checkErr(b.t, b.disk.Remove(binfmt)); b.write(binfmt+"-late", binfmtOn) }, 1, true},
		"desligado":      {func(b *windowsBox) { b.write(binfmt, "disabled\ninterpreter /init\n") }, 0, false},
		"sem_montagem":   {func(b *windowsBox) { b.write("/proc/mounts", "") }, 0, false},
		"sem_powershell": {func(b *windowsBox) { checkErr(b.t, b.disk.Remove("/mnt/c"+shellPath)) }, 0, false},
		"nao_roda":       {func(b *windowsBox) { b.err = errors.New("exec format error") }, 1, false},
		"limite":         {func(b *windowsBox) { b.err = host.ErrLimit }, 1, false},
		"codigo_1":       {func(b *windowsBox) { b.res.Code = 1 }, 1, false},
		"windows_em_e": {func(b *windowsBox) {
			checkErr(b.t, b.disk.Remove("/mnt/c"+shellPath))
			b.write("/proc/mounts", mountC+`E:\134 /mnt/e 9p rw,aname=drvfs;path=E:\ 0 0`+"\n")
			b.write("/mnt/e"+shellPath, "MZ")
		}, 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			c.change(b)
			_, err := b.read().Hosts(context.Background())
			if (err == nil) != c.works || len(b.calls) != c.calls {
				t.Errorf("%v, %d chamadas", err, len(b.calls))
			}
		})
	}
}

// O cancelamento chega a quem chamou como cancelamento.
func TestCancelado(t *testing.T) {
	b := newBox(t)
	b.err = context.Canceled
	if _, err := b.read().Hosts(context.Background()); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}
