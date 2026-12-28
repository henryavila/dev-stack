package linux

import (
	"context"
	"errors"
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

// TestEditHostsFalha falha em cada comando: o arquivo fica como estava, no
// rename e na escrita no lugar.
func TestEditHostsFalha(t *testing.T) {
	for name, mount := range map[string]string{"arquivo": "", "montagem": mountLine} {
		for kind, fault := range map[string]error{"codigo": nil, "limite": host.ErrLimit, "sudo_vence": host.ErrNoRoot} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				for at := 0; ; at++ {
					p, b := newBox(t)
					checkErr(t, b.disk.WriteFile(mountsFile, []byte(mount), 0o444))
					checkErr(t, b.disk.WriteFile(hostsFile, []byte("x"), 0o644))
					b.hook = func(n int, c host.Call) (bool, error) {
						if hit := n == at || (n > at && kind == "sudo_vence"); hit {
							if strings.HasPrefix(b.calls[n], "cp") && strings.HasSuffix(b.calls[n], hostsFile) && fault != host.ErrNoRoot {
								checkErr(t, b.disk.WriteFile(hostsFile, []byte("metade"), 0o644))
							}
							return true, fault
						}
						return false, nil
					}
					err := p.EditHosts(context.Background(), []string{"a.test"}, nil)
					if len(b.calls) <= at {
						break
					}
					cleaning := strings.HasPrefix(b.calls[at], "rm")
					if got := b.read(hostsFile); err == nil || (got != "x" && !cleaning) {
						t.Errorf("falha em %q: %q, %v", b.calls[at], got, err)
					}
					if errors.Is(err, host.ErrNoRoot) && b.read(hostsFile) != "x" {
						t.Errorf("ErrNoRoot com o arquivo mudado em %q", b.calls[at])
					}
				}
			})
		}
	}
}

// TestEditHostsSemVolta: sem conseguir repor, o erro diz onde está a cópia.
func TestEditHostsSemVolta(t *testing.T) {
	p, b := newBox(t)
	checkErr(t, b.disk.WriteFile(mountsFile, []byte(mountLine), 0o444))
	checkErr(t, b.disk.WriteFile(hostsFile, []byte("x"), 0o644))
	b.hook = func(n int, _ host.Call) (bool, error) {
		return strings.HasPrefix(b.calls[n], "cp") && strings.HasSuffix(b.calls[n], hostsFile), nil
	}
	saved := backupName(hostsFile)
	checkErr(t, p.EditHosts(context.Background(), []string{"a.test"}, nil), "pela metade", saved)
	if b.read(saved) != "x" {
		t.Errorf("a cópia = %q", b.read(saved))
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
	if len(b.ran("mv")) != 0 || b.read(hostsFile) != blockA {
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
