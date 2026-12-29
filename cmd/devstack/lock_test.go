package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const lockVersion = "v0.1.0"

// longVersion é uma versão de release com n caracteres.
func longVersion(n int) string { return "v1.0." + strings.Repeat("1", n-len("v1.0.")) }

// versionOf é a versão que o lock diz, para conferir o que cada leitor leu.
func versionOf(lock string) string {
	_, rest, _ := strings.Cut(lock, "version = \"")
	version, _, _ := strings.Cut(rest, "\"")
	return version
}

// lockForm é o lock na forma do ADR 0030. %H é um SHA-256 na forma certa.
func lockForm() (head, sums string) {
	return "schema = 1\n\n[devstack]\nversion = \"" + lockVersion + "\"\n\n",
		"[devstack.sha256]\nlinux-amd64 = \"%H\"\nlinux-arm64 = \"%H\"\n"
}

// acceptedLocks e refusedLocks são a tabela comum dos dois leitores do
// devstack.lock.
func acceptedLocks() map[string]string {
	head, sums := lockForm()
	form := head + sums
	return map[string]string{
		"versão de 32":             strings.Replace(form, lockVersion, longVersion(32), 1),
		"forma do ADR":             form,
		"sem linhas vazias":        strings.ReplaceAll(form, "\n\n", "\n"),
		"sem quebra no fim":        strings.TrimSuffix(form, "\n"),
		"seção antes":              strings.Replace(form, "[devstack]", "[runtimes]\nnode = \"24\"\n[devstack]", 1),
		"seção no meio":            head + "[[runtimes.node]]\nversion = \"v9.9.9\"\n" + sums,
		"seção depois":             form + "[a_b-1.c]\n# nota\n  x = [\n  1,\n]\n\tschema = 2\r\n",
		"seção parecida":           form + "[devstack-outro]\nversion = \"v9.9.9\"\n",
		"chaves de mesmo nome":     form + "[x]\nlinux-amd64 = 'x'\n",
		"nulo em seção ignorada":   form + "[x]\ny = 1\x00z\n",
		"bytes soltos na ignorada": form + "[x]\n\xff\xfe\n",
	}
}

func refusedLocks() map[string]string {
	head, sums := lockForm()
	form := head + sums
	refuse := map[string]string{
		"vazio":               "",
		"schema 2":            strings.Replace(form, "schema = 1", "schema = 2", 1),
		"sem schema":          strings.TrimPrefix(form, "schema = 1\n"),
		"schema repetido":     "schema = 1\n" + form,
		"CRLF":                strings.ReplaceAll(form, "\n", "\r\n"),
		"BOM":                 "\ufeff" + form,
		"comentário":          "# feito à mão\n" + form,
		"comentário no fim":   strings.Replace(form, "schema = 1", "schema = 1 # v1", 1),
		"linha só com espaço": strings.Replace(form, "\n\n", "\n \n", 1),
		"sem espaço no igual": strings.Replace(form, "schema = 1", "schema=1", 1),
		"espaço no começo":    strings.Replace(form, "version", "  version", 1),
		"aspas simples":       strings.ReplaceAll(form, "\"", "'"),
		"sem aspas":           strings.Replace(form, "\""+lockVersion+"\"", lockVersion, 1),
		"aspa sem fechar":     strings.Replace(form, lockVersion+"\"", "", 1),
		"versão de 33":        strings.Replace(form, lockVersion, longVersion(33), 1),
		"hash com g":          strings.Replace(form, "%H", strings.Repeat("a", 63)+"g", 1),
		"chave depois de outra seção": strings.Replace(
			strings.Replace(form, "[devstack]\n", "[runtimes]\n[devstack]\n", 1),
			"\n\n[devstack.sha256]", "\ncanal = \"x\"\n[devstack.sha256]", 1),
		"versão sem a aspa final": strings.Replace(form, lockVersion+"\"", lockVersion, 1),
		"hash sem a aspa final":   strings.Replace(form, "%H\"", "%H", 1),
		"chave em devstack":       strings.Replace(form, "\n\n[devstack.sha256]", "\ncanal = \"x\"\n[devstack.sha256]", 1),
		"chave em sha256":         form + "darwin-arm64 = \"%H\"\n",
		"versão repetida":         strings.Replace(form, "\n\n[devstack.sha256]", "\nversion = \"v0.2.0\"\n[devstack.sha256]", 1),
		"hash repetido":           strings.Replace(form, "linux-arm64", "linux-amd64", 1),
		"devstack repetida":       form + "[devstack]\nversion = \"v0.2.0\"\n",
		"sha256 repetida":         form + "[runtimes]\n" + sums,
		"sem uma plataforma":      head + "[devstack.sha256]\nlinux-amd64 = \"%H\"\n",
		"sem v":                   strings.Replace(form, lockVersion, "0.1.0", 1),
		"pré-release":             strings.Replace(form, lockVersion, "v0.1.0-rc1", 1),
		"duas partes":             strings.Replace(form, lockVersion, "v0.1", 1),
		"zero à esquerda":         strings.Replace(form, lockVersion, "v0.01.0", 1),
		"versão enorme":           strings.Replace(form, lockVersion, "v1.0.11111111111111111111111111111111", 1),
		"nulo depois da versão":   strings.Replace(form, lockVersion+"\"", lockVersion+"\"\x00x", 1),
		"hash curto":              strings.Replace(form, "%H", strings.Repeat("a", 63), 1),
		"hash longo":              strings.Replace(form, "%H", "%Ha", 1),
		"hash em maiúsculas":      strings.Replace(form, "%H", strings.Repeat("A", 64), 1),
		"chave antes da seção":    strings.Replace(form, "[devstack]", "x = 1\n[devstack]", 1),
		"seção antes do schema":   "[runtimes]\n" + form,
		"seção entre os hashes":   strings.Replace(form, "linux-arm64", "[x]\nlinux-arm64", 1),
		"seção antes da versão":   strings.Replace(form, "version", "[x]\nversion", 1),
		"várias linhas":           form + "[x]\ny = \"\"\"\n",
		"várias linhas simples":   form + "[x]\ny = '''\n",
	}
	addHeaders(refuse, form)
	return refuse
}

// addHeaders põe no fim do lock um cabeçalho que nenhum dos dois aceita.
func addHeaders(refuse map[string]string, form string) {
	for name, header := range map[string]string{
		"recuado": " [devstack]", "com tabulação": "\t[devstack.sha256]", "com espaço dentro": "[ devstack ]",
		"com espaço no fim": "[devstack] ", "com aspas": "[\"devstack\"]", "com comentário": "[x] # y",
		"com CR": "[x]\r", "sem fechar": "[x", "vazio": "[]", "com ponto sobrando": "[x.]",
		"lista de devstack": "[[devstack]]", "lista de sha256": "[[devstack.sha256]]", "lista mal fechada": "[[x]",
	} {
		refuse["cabeçalho "+name] = form + header + "\n"
	}
	// Só dentro de outra seção o cabeçalho não visto passaria: no fim da forma,
	// qualquer linha a mais é recusada.
	for name, blank := range map[string]string{"\\v": "\v", "\\f": "\f", "CR": "\r"} {
		refuse["cabeçalho recuado por "+name] = form + "[x]\n" + blank + "[devstack]\n"
	}
}

// isolatedBin é o PATH do fetch.sh: só o que ele usa, o awk pedido e um curl
// que não baixa nada.
func isolatedBin(t *testing.T, awk string) string {
	t.Helper()
	bin := t.TempDir()
	links := map[string]string{"awk": awk}
	for _, name := range []string{"chmod", "mkdir", "mktemp", "mv", "rm", "sha256sum", "stat", "uname"} {
		links[name] = name
	}
	for name, program := range links {
		path, err := exec.LookPath(program)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte("#!/bin/sh\nexit 22\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// fetchReads diz se o fetch.sh aceitou o lock do projeto: aceito, ele chega ao
// download, que aqui sempre falha; recusado, sai 2 citando o arquivo.
func fetchReads(t *testing.T, bin, project, version string) bool {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../preflight/fetch.sh")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bash, script, "--project", project, "--base-url", "file:///sem-origem")
	cmd.Env = []string{"PATH=" + bin, "HOME=" + t.TempDir()}
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("fetch.sh: %v\n%s", err, out)
	}
	switch {
	case exit.ExitCode() == 1 && strings.Contains(string(out), "o download de "+version+" "):
		return true
	case exit.ExitCode() == 2 && strings.Contains(string(out), "devstack.lock"):
		return false
	}
	t.Fatalf("fetch.sh saiu %d: %s", exit.ExitCode(), out)
	return false
}

// binaryReads diz o mesmo do devstack: aceito, o check de prod compara a
// versão lida; recusado, o problema é do lock.
func binaryReads(t *testing.T, s sandbox, version string) bool {
	t.Helper()
	_, out, errb := s.run(t, "", "check", "--profile", "prod", "--project", "p", "--json")
	items := envelope(t, out).Items
	switch {
	case len(items) > 0 && items[0].ID == "devstack/version" && strings.Contains(items[0].Detail+items[0].Label, version):
		return true
	case len(items) == 1 && items[0].ID == "validate:.devstack/devstack.lock":
		return false
	}
	t.Fatalf("check: %s %s", out, errb)
	return false
}

// A mesma tabela de locks passa pelo Go e pelo preflight/fetch.sh (ADR 0030,
// item 3): os dois aceitam e recusam o mesmo, com mawk e com gawk.
func TestLockDoisLeitores(t *testing.T) {
	var bins []string
	for _, awk := range []string{"mawk", "gawk"} {
		if _, err := exec.LookPath(awk); err == nil {
			bins = append(bins, isolatedBin(t, awk))
		}
	}
	if len(bins) == 0 {
		bins = append(bins, isolatedBin(t, "awk"))
	}
	s := newSandbox(t)
	s.project(t, "p", goodTOML+"[profiles.prod]\n")
	project := filepath.Join(s.root, "p")
	for _, table := range []struct {
		want  bool
		cases map[string]string
	}{{true, acceptedLocks()}, {false, refusedLocks()}} {
		for name, text := range table.cases {
			t.Run(name, func(t *testing.T) {
				lock := strings.ReplaceAll(text, "%H", strings.Repeat("0a", 32))
				if err := os.WriteFile(filepath.Join(project, ".devstack", "devstack.lock"), []byte(lock), 0o644); err != nil {
					t.Fatal(err)
				}
				if got := binaryReads(t, s, versionOf(lock)); got != table.want {
					t.Errorf("devstack aceitou = %v, quer %v", got, table.want)
				}
				for _, bin := range bins {
					if got := fetchReads(t, bin, project, versionOf(lock)); got != table.want {
						t.Errorf("fetch.sh aceitou = %v, quer %v", got, table.want)
					}
				}
			})
		}
	}
}
