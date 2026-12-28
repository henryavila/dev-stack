package linux

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	blockA  = "# devstack:begin\n127.0.0.1 a.test\n# devstack:end\n"
	blockAB = "# devstack:begin\n127.0.0.1 a.test\n127.0.0.1 b.test\n# devstack:end\n"
)

func crlf(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

func TestEditHostsTexto(t *testing.T) {
	const base = "127.0.0.1\tlocalhost\n"
	cases := []struct {
		name, in, add, remove, want string
	}{
		{"vazio", "", "a.test", "", blockA},
		{"sem_bloco", base, "b.test a.test b.test", "", base + blockAB},
		{"sem_quebra_final", "127.0.0.1 x", "a.test", "", "127.0.0.1 x\n" + strings.TrimSuffix(blockA, "\n")},
		{"crlf", crlf(base), "a.test", "", crlf(base + blockA)},
		{"crlf_sem_quebra_final", crlf(base) + "::1 x", "a.test", "", crlf(base + "::1 x\n" + strings.TrimSuffix(blockA, "\n"))},
		{"bytes_estranhos", "\xff\x00 \r x\n", "a.test", "", "\xff\x00 \r x\n" + blockA},
		{"bloco_certo", base + blockA + "::1 x", "a.test", "nunca.test", base + blockA + "::1 x"},
		{"bloco_certo_em_outra_forma", " # devstack:begin \n127.0.0.1\tb.test a.test\n\n# devstack:end", "a.test", "",
			" # devstack:begin \n127.0.0.1\tb.test a.test\n\n# devstack:end"},
		{"bloco_velho", base + blockA + "::1 x", "b.test", "", base + blockAB + "::1 x"},
		{"bloco_crlf_no_meio", base + crlf(blockA) + "::1 x\n", "b.test", "", base + crlf(blockAB) + "::1 x\n"},
		{"tira_um", base + blockAB, "", "b.test", base + blockA},
		{"tira_todos", base + blockAB + "::1 x", "", "a.test b.test", base + "::1 x"},
		{"so_o_bloco", blockA, "", "a.test", ""},
		{"nada", base, "", "a.test", base},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := editHosts(c.in, strings.Fields(c.add), strings.Fields(c.remove))
			checkErr(t, err)
			if got != c.want {
				t.Fatalf("= %q\nquer %q", got, c.want)
			}
			if again, err := editHosts(got, strings.Fields(c.add), strings.Fields(c.remove)); err != nil || again != got {
				t.Errorf("de novo = %q, %v", again, err)
			}
			// Tirar o que se somou devolve o arquivo, byte a byte.
			if strings.Contains(c.in, "devstack") {
				return
			}
			if back, err := editHosts(got, nil, strings.Fields(c.add)); err != nil || back != c.in {
				t.Errorf("a volta = %q, %v; quer %q", back, err, c.in)
			}
		})
	}
}

func TestHostsRecusa(t *testing.T) {
	for name, c := range map[string]struct{ in, err string }{
		"dois_blocos":    {blockA + "x\n" + blockA, "linha 5: há mais de um começo"},
		"comeco_dobrado": {"# devstack:begin\n" + blockA, "mais de um começo"},
		"sem_fim":        {"x\n# devstack:begin\n127.0.0.1 a.test\n", "não tem fim"},
		"sem_fim_colado": {strings.TrimSuffix(blockA, "\n") + "10.0.0.1 x\n", "só cabem linhas"},
		"sem_comeco":     {"# devstack:end\n", "sem começo"},
		"fim_dobrado":    {blockA + "# devstack:end\n", "sem começo"},
		"nome_de_fora":   {"# devstack:begin\n127.0.0.1 a.com\n# devstack:end\n", "linha 2"},
		"outro_endereco": {"# devstack:begin\n10.0.0.1 a.test\n# devstack:end\n", "só cabem linhas"},
		"so_o_endereco":  {"# devstack:begin\n127.0.0.1\n# devstack:end\n", "só cabem linhas"},
		"comentario":     {"# devstack:begin\n# meu\n# devstack:end\n", "só cabem linhas"},
	} {
		t.Run(name, func(t *testing.T) {
			p, b := newBox(t)
			checkErr(t, b.disk.WriteFile(hostsFile, []byte(c.in), 0o644))
			checkErr(t, p.EditHosts(context.Background(), []string{"b.test"}, nil), hostsFile, c.err)
			names, err := p.Hosts(context.Background())
			checkErr(t, err, c.err)
			if b.read(hostsFile) != c.in || len(b.calls) != 0 || names != nil {
				t.Errorf("rodou %q; nomes %q", b.calls, names)
			}
		})
	}
}

const mountLine = "90 85 8:48 /x/hosts /etc/hosts rw - ext4 /dev/sdd rw\n"

func TestEditHosts(t *testing.T) {
	ctx := context.Background()
	for name, mount := range map[string]string{"arquivo": "85 69 8:48 / /etc/hosts.d rw\n", "montagem": mountLine} {
		t.Run(name, func(t *testing.T) {
			p, b := newBox(t)
			checkErr(t, b.disk.WriteFile(mountsFile, []byte(mount), 0o444))
			checkErr(t, b.disk.WriteFile(hostsFile, []byte("x"), 0o644))
			checkErr(t, p.EditHosts(ctx, []string{"b.test", "a.test"}, nil))
			names, err := p.Hosts(ctx)
			if err != nil || !slices.Equal(names, []string{"a.test", "b.test"}) {
				t.Errorf("Hosts = %q, %v", names, err)
			}
			onto := func(program string) int {
				return len(slices.DeleteFunc(b.ran(program), func(c string) bool { return !strings.HasSuffix(c, " "+hostsFile) }))
			}
			if inPlace := name == "montagem"; (onto("mv") == 0) != inPlace || (onto("cp") == 1) != inPlace {
				t.Errorf("rodou %q", b.calls)
			}
			checkClean(t, b)
			b.calls = nil
			checkErr(t, p.EditHosts(ctx, []string{"a.test"}, []string{"c.test"}))
			if len(b.calls) != 0 {
				t.Errorf("sem mudança, rodou %q", b.calls)
			}
			checkErr(t, p.EditHosts(ctx, nil, []string{"a.test", "b.test"}))
			if got := b.read(hostsFile); got != "x" {
				t.Errorf("a volta = %q", got)
			}
		})
	}
}

// hostsBox é um disco com o /etc/hosts de old, num ponto de montagem ou não.
func hostsBox(t *testing.T, inPlace bool, old string) *box {
	t.Helper()
	_, b := newBox(t)
	if inPlace {
		checkErr(t, b.disk.WriteFile(mountsFile, []byte(mountLine), 0o444))
	}
	checkErr(t, b.disk.WriteFile(hostsFile, []byte(old), 0o664))
	return b
}

const (
	hostsOld  = "127.0.0.1 localhost\n10.0.0.1 da-pessoa\n"
	savedCopy = "/etc/devstack/hosts.antes"
	nextCopy  = "/etc/devstack/hosts.novo"
)

// isWrite diz se o comando escreve por cima do /etc/hosts.
func isWrite(call string) bool {
	return strings.HasPrefix(call, "cp ") && strings.HasSuffix(call, " "+hostsFile)
}

// checkHostsClean confere o conteúdo, o modo, e que nenhuma cópia sobrou.
func checkHostsClean(t *testing.T, b *box, want string) {
	t.Helper()
	if got := b.tree()[hostsFile]; got != "-rw-rw-r-- "+want {
		t.Errorf("hosts = %q, quer %q; rodou %q", got, want, b.calls)
	}
	if b.has(savedCopy) || b.has(nextCopy) {
		t.Errorf("sobraram cópias: %q", b.tree())
	}
	checkClean(t, b)
}

// TestEditHostsFalha falha em cada comando: o arquivo fica como estava, no
// rename e na escrita no lugar, e repetir conclui.
func TestEditHostsFalha(t *testing.T) {
	ctx := context.Background()
	for _, inPlace := range []bool{false, true} {
		for _, kind := range []string{"codigo", "limite", "sudo_vence", "cancela"} {
			t.Run(fmt.Sprintf("%v/%s", inPlace, kind), func(t *testing.T) {
				for at := 0; ; at++ {
					b := hostsBox(t, inPlace, hostsOld)
					run, cancel := context.WithCancel(ctx)
					b.hook = func(n int, _ host.Call) (bool, error) {
						switch {
						case kind == "sudo_vence" && n >= at:
							return true, host.ErrNoRoot
						case n != at:
							return false, nil
						case kind == "cancela":
							cancel()
							return false, nil
						case isWrite(b.calls[n]): // parou no meio
							checkErr(t, b.disk.WriteFile(hostsFile, []byte(hostsOld[:30]), 0o664))
						}
						return true, map[string]error{"limite": host.ErrLimit}[kind]
					}
					err := b.platform().EditHosts(run, []string{"a.test"}, nil)
					cancel()
					if len(b.calls) <= at {
						break
					}
					checkHostsFailed(t, b, at, kind, err)
					b.hook = nil
					checkErr(t, b.platform().EditHosts(ctx, []string{"a.test"}, nil))
					checkHostsClean(t, b, hostsOld+blockA)
				}
			})
		}
	}
}

func checkHostsFailed(t *testing.T, b *box, at int, kind string, err error) {
	t.Helper()
	got, call := b.read(hostsFile), b.calls[at]
	if err == nil { // o cancelamento que chega com tudo conferido
		if kind != "cancela" || !strings.HasPrefix(call, "rm") {
			t.Errorf("falha em %q: sem erro", call)
		}
		checkHostsClean(t, b, hostsOld+blockA)
	}
	if kind == "sudo_vence" && errors.Is(err, host.ErrNoRoot) != (got == hostsOld) {
		t.Errorf("em %q, com o arquivo %q: %v", call, got, err)
	}
	written := slices.ContainsFunc(b.calls[:at], isWrite) || strings.HasPrefix(call, "mv") && strings.HasSuffix(call, " "+hostsFile)
	if written {
		return // já tinha o conteúdo novo; a falha foi depois
	}
	if got != hostsOld {
		t.Errorf("falha em %q: %q", call, got)
	}
	if kind == "cancela" {
		checkHostsClean(t, b, hostsOld)
	}
}

// TestEditHostsMorre mata o processo em cada passo da escrita no lugar, com o
// cp cortado em vários pontos. Repetir, com os mesmos nomes ou com outros, não
// perde nenhuma linha da pessoa.
func TestEditHostsMorre(t *testing.T) {
	ctx := context.Background()
	for _, cut := range []int{-1, 0, 5, 25, len(hostsOld), len(hostsOld) + 8, len(hostsOld) + len(blockA) - 1} {
		for _, name := range []string{"a.test", "b.test"} {
			t.Run(fmt.Sprintf("%d/%s", cut, name), func(t *testing.T) {
				for at := 0; ; at++ {
					b := hostsBox(t, true, hostsOld)
					died := b.dies(at, func(p *platform) error { return p.EditHosts(ctx, []string{"a.test"}, nil) })
					if !died {
						break
					}
					if cut >= 0 && isWrite(b.calls[at]) {
						checkErr(t, b.disk.WriteFile(hostsFile, []byte((hostsOld + blockA)[:cut]), 0o664))
					}
					if names, err := b.platform().Hosts(ctx); err != nil || (b.has(savedCopy) && names != nil) {
						t.Errorf("morte depois de %q: Hosts = %q, %v", b.calls[at], names, err)
					}
					block := b.read(hostsFile) == hostsOld+blockA
					want := hostsOld + strings.ReplaceAll(blockA, "a.test", name)
					if block && name == "b.test" {
						want = hostsOld + blockAB
					}
					checkErr(t, b.platform().EditHosts(ctx, []string{name}, nil))
					checkHostsClean(t, b, want)
				}
			})
		}
	}
}

// TestEditHostsMorreNaVolta: a queda durante a reposição não perde a cópia, e o
// que ela cortou também se conserta.
func TestEditHostsMorreNaVolta(t *testing.T) {
	ctx, old := context.Background(), hostsOld+"::1 x\n"
	for _, now := range []string{"", "127", hostsOld + "::", hostsOld + blockA[:9]} {
		for cut := range len(old) + 1 {
			b := hostsBox(t, true, now)
			checkErr(t, b.disk.MkdirAll("/etc/devstack", 0o755))
			checkErr(t, b.disk.WriteFile(savedCopy, []byte(old), 0o644))
			checkErr(t, b.disk.WriteFile(nextCopy, []byte(hostsOld+blockA+"::1 x\n"), 0o644))
			if !b.dies(0, func(p *platform) error { return p.EditHosts(ctx, nil, nil) }) || !isWrite(b.calls[0]) {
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
	checkErr(t, b.disk.MkdirAll("/etc/devstack", 0o755))
	checkErr(t, b.disk.WriteFile(savedCopy, []byte(hostsOld), 0o644))
	checkErr(t, b.disk.WriteFile(nextCopy, []byte(hostsOld+blockA), 0o644))
	before := b.tree()
	checkErr(t, b.platform().EditHosts(context.Background(), []string{"a.test"}, nil), hostsFile, savedCopy)
	if !sameTree(before, b.tree()) || len(b.calls) != 0 {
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

// TestEditHostsSemVolta: sem conseguir repor, o erro diz onde está a cópia.
func TestEditHostsSemVolta(t *testing.T) {
	b := hostsBox(t, true, hostsOld)
	b.hook = func(n int, _ host.Call) (bool, error) {
		if !isWrite(b.calls[n]) {
			return false, nil
		}
		checkErr(t, b.disk.WriteFile(hostsFile, nil, 0o664))
		return true, nil
	}
	checkErr(t, b.platform().EditHosts(context.Background(), []string{"a.test"}, nil), savedCopy)
	if b.read(savedCopy) != hostsOld {
		t.Errorf("a cópia = %q", b.read(savedCopy))
	}
}

// TestEditHostsCorrida: o que outro programa gravou no meio não se perde.
func TestEditHostsCorrida(t *testing.T) {
	p, b := newBox(t)
	b.after = func(n int) {
		if strings.HasPrefix(b.calls[n], "sha256sum") {
			checkErr(t, b.disk.WriteFile(hostsFile, []byte("do WSL\n"), 0o644))
		}
	}
	checkErr(t, p.EditHosts(context.Background(), []string{"a.test"}, nil), "outro programa mudou")
	if got := b.read(hostsFile); got != "do WSL\n" {
		t.Errorf("= %q", got)
	}
	checkClean(t, b)
}

// linkFS mostra um nome como link, que o fake não tem.
type linkFS struct {
	host.FS
	link string
}

type linkEntry struct{ fs.DirEntry }

func (linkEntry) Type() fs.FileMode { return fs.ModeSymlink }

func (f linkFS) ReadDir(dir string) ([]fs.DirEntry, error) {
	entries, err := f.FS.ReadDir(dir)
	for i, e := range entries {
		if strings.TrimSuffix(dir, "/")+"/"+e.Name() == f.link {
			entries[i] = linkEntry{e}
		}
	}
	return entries, err
}

// TestEditHostsLink: o link continua link; quem muda é o arquivo dele.
func TestEditHostsLink(t *testing.T) {
	p, b := newBox(t)
	checkErr(t, b.disk.WriteFile(hostsFile, nil, 0o644))
	p.files = linkFS{FS: b.disk, link: hostsFile}
	checkErr(t, p.EditHosts(context.Background(), []string{"a.test"}, nil))
	moved := func(c string) bool { return strings.HasPrefix(c, "mv") && strings.HasSuffix(c, " "+hostsFile) }
	if slices.ContainsFunc(b.calls, moved) || b.read(hostsFile) != blockA {
		t.Errorf("rodou %q", b.calls)
	}
}

func TestEditHostsSemVer(t *testing.T) {
	p, b := newBox(t)
	checkErr(t, b.disk.Remove(mountsFile))
	checkErr(t, p.EditHosts(context.Background(), []string{"a.test"}, nil), "mountinfo")
	if len(b.calls) != 0 {
		t.Errorf("rodou %q", b.calls)
	}
}
