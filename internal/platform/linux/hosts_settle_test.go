package linux

import (
	"context"
	"strings"
	"testing"
)

// TestEditHostsMorreNaVolta: a queda durante a reposição não perde a cópia, e o
// que ela cortou também se conserta.
func TestEditHostsMorreNaVolta(t *testing.T) {
	ctx, old := context.Background(), hostsOld+"::1 x\n"
	for _, now := range []string{"", "127", hostsOld + "::", hostsOld + blockA[:9]} {
		for cut := range len(old) + 1 {
			b := hostsBox(t, true, now)
			withDirs(t, b.disk, newDir)
			checkErr(t, b.disk.WriteFile(savedCopy, []byte(old), 0o644))
			checkErr(t, b.disk.WriteFile(nextCopy, []byte(hostsOld+blockA+"::1 x\n"), 0o644))
			const cp = 2 // depois dos dois stat
			if !b.dies(cp, func(p *platform) error { return p.EditHosts(ctx, nil, nil) }) || !isWrite(b.calls[cp]) {
				t.Fatalf("%q: rodou %q", now, b.calls)
			}
			if b.read(savedCopy) != old {
				t.Fatalf("a cópia virou %q", b.read(savedCopy))
			}
			checkErr(t, b.disk.WriteFile(hostsFile, []byte(old[:cut]), 0o664))
			checkErr(t, b.platform().EditHosts(ctx, nil, nil))
			checkHostsClean(t, b, old)
		}
	}
}

// TestEditHostsMudadoDepois: com a cópia presente e um arquivo que não é nenhum
// dos dois textos nem um pedaço deles, nada é escrito.
func TestEditHostsMudadoDepois(t *testing.T) {
	b := hostsBox(t, true, "10.0.0.9 outra\n")
	withDirs(t, b.disk, newDir)
	checkErr(t, b.disk.WriteFile(savedCopy, []byte(hostsOld), 0o644))
	checkErr(t, b.disk.WriteFile(nextCopy, []byte(hostsOld+blockA), 0o644))
	before := b.tree()
	checkErr(t, b.platform().EditHosts(context.Background(), []string{"a.test"}, nil), hostsFile, savedCopy)
	if !sameTree(before, b.tree()) || len(b.ran("stat")) != len(b.calls) {
		t.Errorf("rodou %q", b.calls)
	}
}

// TestEditHostsNaoConfere: o cp que diz que deu certo e não gravou o pedido é
// erro. O cortado volta; o que não se reconhece fica, com a cópia.
func TestEditHostsNaoConfere(t *testing.T) {
	for wrote, restored := range map[string]bool{hostsOld[:9]: true, "outra coisa": false} {
		b := hostsBox(t, true, hostsOld)
		b.after = func(n int) {
			if isWrite(b.calls[n]) && strings.Contains(b.calls[n], nextCopy) {
				checkErr(t, b.disk.WriteFile(hostsFile, []byte(wrote), 0o664))
			}
		}
		checkErr(t, b.platform().EditHosts(context.Background(), []string{"a.test"}, nil), "não é o de "+nextCopy)
		if restored {
			checkHostsClean(t, b, hostsOld)
		} else if b.read(savedCopy) != hostsOld || b.read(hostsFile) != wrote {
			t.Errorf("disco = %q", b.tree())
		}
	}
}

// TestEditHostsCopiaEstranha: a cópia só vale numa pasta só de root e sendo um
// arquivo comum de root: um link levaria outro arquivo ao /etc/hosts.
func TestEditHostsCopiaEstranha(t *testing.T) {
	for _, c := range []struct{ name, said, err string }{
		{"/etc/devstack", "directory:755:1000", "tem de ser uma pasta de root"},
		{"/etc/devstack", "directory:775:0", "tem de ser uma pasta de root"},
		{savedCopy, "symbolic link:777:0", savedCopy + " tem de ser um arquivo comum de root"},
		{savedCopy, "regular file:644:1000", savedCopy + " tem de ser"},
		{savedCopy, "regular file:666:0", savedCopy + " tem de ser"},
		{nextCopy, "symbolic link:777:0", nextCopy + " tem de ser um arquivo comum de root"},
		{nextCopy, "directory:755:0", nextCopy + " tem de ser"},
	} {
		for _, now := range []string{"127", hostsOld} {
			b := hostsBox(t, true, now)
			withDirs(t, b.disk, newDir)
			checkErr(t, b.disk.WriteFile(savedCopy, []byte(hostsOld), 0o644))
			checkErr(t, b.disk.WriteFile(nextCopy, []byte(hostsOld+blockA), 0o644))
			b.stat = map[string]string{c.name: c.said}
			before := b.tree()
			checkErr(t, b.platform().EditHosts(context.Background(), nil, nil), c.err)
			if !sameTree(before, b.tree()) || len(b.ran("stat")) != len(b.calls) {
				t.Errorf("%s %s: rodou %q", c.name, c.said, b.calls)
			}
		}
	}
}

// TestEditHostsSoUmaCopia: a que sobrou sozinha também se acerta, vazia ou não.
func TestEditHostsSoUmaCopia(t *testing.T) {
	for _, name := range []string{savedCopy, nextCopy} {
		b := hostsBox(t, true, "")
		withDirs(t, b.disk, newDir)
		checkErr(t, b.disk.WriteFile(name, []byte{}, 0o644))
		checkErr(t, b.platform().EditHosts(context.Background(), []string{"a.test"}, nil))
		checkHostsClean(t, b, blockA)
	}
}

// TestEditHostsCorridaNoLugar: o que outro programa grava antes de a cópia
// nascer fica como ele deixou, e repetir conclui.
func TestEditHostsCorridaNoLugar(t *testing.T) {
	ctx, theirs := context.Background(), "do WSL\n"
	for _, dest := range []string{nextCopy, savedCopy} {
		b := hostsBox(t, true, hostsOld)
		b.after = func(n int) {
			if b.calls[n] == "sha256sum -- "+newDir+"/"+stageName(dest) {
				checkErr(t, b.disk.WriteFile(hostsFile, []byte(theirs), 0o664))
			}
		}
		checkErr(t, b.platform().EditHosts(ctx, []string{"a.test"}, nil), "outro programa mudou")
		checkHostsClean(t, b, theirs)
		b.after = nil
		checkErr(t, b.platform().EditHosts(ctx, []string{"a.test"}, nil))
		checkHostsClean(t, b, theirs+blockA)
	}
}
