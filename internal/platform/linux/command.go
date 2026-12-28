package linux

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/henryavila/dev-stack/internal/host"
)

// maxOutput é quanto da saída de um comando vai para o erro, em caracteres.
const maxOutput = 500

// query monta uma chamada de observação. As saídas são lidas por programa: o
// idioma é fixo.
func query(limit time.Duration, argv ...string) host.Call {
	return host.Call{Argv: argv, Limit: limit, Env: []string{"LC_ALL=C"}}
}

// root monta uma chamada de root. O Exec recusa Env com Root, porque o sudo a
// descartaria: as variáveis vão pelo env, no argv.
func root(limit time.Duration, argv ...string) host.Call {
	return host.Call{Argv: append([]string{"env", "LC_ALL=C"}, argv...), Limit: limit, Root: true}
}

// run roda c e devolve o stdout. Código diferente de zero é erro; what diz o
// que se tentava fazer.
func (p *platform) run(ctx context.Context, what string, c host.Call) (string, error) {
	res, err := p.exec.Run(ctx, c)
	if err := failure(what, c, res, err); err != nil {
		return "", err
	}
	return string(res.Stdout), nil
}

// failure descreve o comando que não deu certo, com o que fazer quando se
// sabe; nil quando ele rodou e saiu 0.
func failure(what string, c host.Call, res host.Result, err error) error {
	if err == nil && res.Code == 0 {
		return nil
	}
	said := string(res.Stderr)
	if strings.TrimSpace(said) == "" {
		said = string(res.Stdout)
	}
	var tail string
	if text := clean(said); text != "" {
		tail = ": " + text
	}
	if hint := hintFor(c, said, err); hint != "" {
		tail += "; " + hint
	}
	if err != nil {
		return fmt.Errorf("%s: %w%s", what, err, tail)
	}
	return fmt.Errorf("%s: código %d%s", what, res.Code, tail)
}

func hintFor(c host.Call, said string, err error) string {
	const configure = "rode sudo dpkg --configure -a e repita"
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(said, p) })
	}
	switch {
	case errors.Is(err, host.ErrNoRoot):
		return "o comando não rodou: com o sudo instalado, rode sudo -v e repita"
	case !slices.Contains(c.Argv, "apt-get"):
		return ""
	case errors.Is(err, host.ErrLimit) && !slices.Contains(c.Argv, "install"):
		return "o update não terminou: confira a rede e os repositórios do apt e repita"
	case errors.Is(err, host.ErrLimit):
		return "o dpkg pode ter parado no meio: " + configure
	case has("dpkg was interrupted"):
		return "o dpkg parou no meio de outra instalação: " + configure
	case has("Could not get lock", "Unable to lock", "Unable to acquire the dpkg frontend lock"):
		return "outro programa está usando o apt: espere ele terminar e repita"
	case has("fix-broken"):
		return "há pacotes com dependência quebrada: rode sudo apt --fix-broken install e repita"
	}
	return ""
}

// clean deixa a saída de um comando pronta para uma mensagem: uma linha, sem
// caractere de controle nem de direção, só com o fim, onde os erros ficam.
func clean(s string) string {
	s = strings.ToValidUTF8(s, "?")
	s = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`).ReplaceAllString(s, "")
	var lines []string
	for _, line := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.Map(func(r rune) rune {
			switch {
			case r == '\t':
				return ' '
			case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp):
				return -1
			}
			return r
		}, line)
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	out := []rune(strings.Join(lines, " | "))
	if len(out) > maxOutput {
		return "…" + string(out[len(out)-maxOutput:])
	}
	return string(out)
}
