package config

import (
	"fmt"
	"regexp"
	"strings"
)

const lockFile = ".devstack/devstack.lock"

// Lock é o que o devstack.lock fixa; zerado, o projeto não tem lock.
type Lock struct{ Version string }

// lock lê o devstack.lock, se há um. Os hashes são conferidos na forma, e quem
// os usa é o preflight/fetch.sh.
func (c *checker) lock(files map[string][]byte) Lock {
	data, ok := files[lockFile]
	if !ok {
		return Lock{}
	}
	if len(data) > maxFile {
		c.lockProblem(0, fmt.Sprintf("o arquivo tem %d bytes; o limite é %d (64 KiB)", len(data), maxFile))
		return Lock{}
	}
	r := lockReader{
		header: regexp.MustCompile(`^(\[[A-Za-z0-9_-]+([.][A-Za-z0-9_-]+)*\]|\[\[[A-Za-z0-9_-]+([.][A-Za-z0-9_-]+)*\]\])$`),
		opens:  regexp.MustCompile(`^[ \t\r\f\v]*\[`),
	}
	for i, line := range strings.Split(string(data), "\n") {
		if want := r.read(line); want != "" {
			c.lockProblem(i+1, "esperado "+want+"; a forma é a do ADR 0030, item 3")
			return Lock{}
		}
	}
	if r.n < len(lockForm()) {
		c.lockProblem(0, "incompleto: faltam linhas da forma do ADR 0030, item 3")
		return Lock{}
	}
	return Lock{Version: r.version}
}

// lockProblem não cita o conteúdo do arquivo.
func (c *checker) lockProblem(line int, message string) {
	c.problems = append(c.problems, Problem{File: lockFile, Line: line, Message: message})
}

// lockForm são as linhas com conteúdo das duas seções do devstack, na ordem do
// ADR 0030; das três com valor, só o começo.
func lockForm() []string {
	return []string{
		"schema = 1", "[devstack]", `version = "`,
		"[devstack.sha256]", `linux-amd64 = "`, `linux-arm64 = "`,
	}
}

// lockReader é o awk do preflight/fetch.sh, linha a linha: os dois aceitam e
// recusam o mesmo, e a regra que vale é a de lá. Um leitor de TOML aceitaria
// comentário, aspas simples e espaço a mais.
type lockReader struct {
	n             int  // linhas da forma já lidas
	skipping      bool // dentro de outra seção
	version       string
	header, opens *regexp.Regexp
}

// read consome uma linha e devolve o que se esperava no lugar dela; "" quando
// ela vale.
func (r *lockReader) read(line string) string {
	switch {
	case strings.Contains(line, `"""`) || strings.Contains(line, "'''"):
		return "texto numa linha só"
	case line == "":
		return ""
	}
	// Outra seção só cabe entre partes completas.
	if r.n == 1 || r.n == 3 || r.n == 6 {
		if skip, want := r.other(line); skip || want != "" {
			return want
		}
	}
	if r.n == len(lockForm()) {
		return "o fim do arquivo"
	}
	form := lockForm()[r.n]
	r.n++
	if strings.HasSuffix(form, `"`) {
		return r.value(line, form)
	}
	if line != form {
		return form
	}
	return ""
}

// other diz se a linha é de outra seção, que é ignorada. Toda linha que começa
// com "[", mesmo recuada, é tratada como cabeçalho: nada ignorado esconde nem
// abre uma das duas seções do devstack.
func (r *lockReader) other(line string) (skip bool, want string) {
	next := "" // depois da sexta linha nada é esperado
	if r.n < len(lockForm()) {
		next = lockForm()[r.n]
	}
	if r.opens.MatchString(line) && line != next {
		bare := strings.NewReplacer("[", "", "]", "").Replace(line)
		if !r.header.MatchString(line) || bare == "devstack" || bare == "devstack.sha256" {
			if next == "" {
				next = "o fim do arquivo"
			}
			return false, next + " ou outra seção"
		}
		r.skipping = true
	}
	if r.skipping && line != next {
		return true, ""
	}
	r.skipping = false
	return false, ""
}

// value confere a linha 'chave = "valor"' que começa por prefix.
func (r *lockReader) value(line, prefix string) string {
	rest, found := strings.CutPrefix(line, prefix)
	value, closed := strings.CutSuffix(rest, `"`)
	if !found || !closed {
		return prefix + `..."`
	}
	if !strings.HasPrefix(prefix, "version") {
		if len(value) != 64 || strings.Trim(value, "0123456789abcdef") != "" {
			return "SHA-256 com 64 dígitos hexadecimais minúsculos"
		}
		return ""
	}
	release := regexp.MustCompile(`^v(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$`)
	if len(value) > 32 || !release.MatchString(value) {
		return "versão no formato v1.2.3"
	}
	r.version = value
	return ""
}
