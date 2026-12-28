package linux

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

// checkPackage é a regra de nome do Debian, sem o "-" nem o "." no fim: para o
// apt, "nginx-" é remover o nginx.
func checkPackage(name string) error {
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*[a-z0-9+]$`).MatchString(name) {
		return fmt.Errorf("nome de pacote inválido: %q", name)
	}
	return nil
}

// packageCall tem a quebra de linha no formato porque um pacote instalado em
// duas arquiteturas sai duas vezes.
func packageCall(name string) host.Call {
	return query(queryLimit, "dpkg-query", "-W", `-f=${db:Status-Status} ${Version}\n`, "--", name)
}

func policyCall(name string) host.Call {
	return query(policyLimit, "apt-cache", "policy", "--", name)
}

// Package devolve a versão sem a época e sem a revisão do Debian.
func (r *reader) Package(ctx context.Context, name string) (host.PackageState, error) {
	if err := cmp.Or(ctx.Err(), checkPackage(name)); err != nil {
		return host.PackageState{}, err
	}
	what, c := "consultar o pacote "+name, packageCall(name)
	res, err := r.observe(ctx, c)
	if err == nil && res.Code == 1 {
		return host.PackageState{}, nil // o dpkg não o conhece; o erro dele é 2
	}
	if err := failure(what, c, res, err); err != nil {
		return host.PackageState{}, err
	}
	st, err := parsePackage(string(res.Stdout))
	if err != nil {
		return host.PackageState{}, fmt.Errorf("%s: %w", what, err)
	}
	return st, nil
}

// parsePackage lê "<estado> <versão>", uma linha por arquitetura. O pacote que
// ficou pela metade não conta como instalado: instalar de novo o completa.
func parsePackage(out string) (host.PackageState, error) {
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	for _, line := range lines {
		status, version, _ := strings.Cut(line, " ")
		switch status {
		case "installed", "triggers-awaited", "triggers-pending":
			if version == "" {
				return host.PackageState{}, fmt.Errorf("saída inesperada do dpkg-query: %q", clean(line))
			}
			return host.PackageState{Installed: true, Version: cleanVersion(version)}, nil
		case "not-installed", "config-files", "half-installed", "unpacked", "half-configured":
		default:
			return host.PackageState{}, fmt.Errorf("saída inesperada do dpkg-query: %q", clean(line))
		}
	}
	return host.PackageState{}, nil
}

// cleanVersion tira a época ("5:") e o que vem depois do primeiro "-" ou "+".
func cleanVersion(v string) string {
	if _, rest, ok := strings.Cut(v, ":"); ok {
		v = rest
	}
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	return v
}

// candidate devolve a versão que o apt instalaria; "" quando não há pacote com
// esse nome exato ou ele não tem versão, como o virtual.
func (r *reader) candidate(ctx context.Context, name string) (string, error) {
	what, c := "consultar a versão disponível de "+name, policyCall(name)
	res, err := r.observe(ctx, c)
	if err := failure(what, c, res, err); err != nil {
		return "", err
	}
	v, err := parsePolicy(string(res.Stdout), name)
	if err != nil {
		return "", fmt.Errorf("%s: %w", what, err)
	}
	return cleanVersion(v), nil
}

// parsePolicy só olha o bloco cujo título é o nome: sem pacote com o nome
// exato, o apt o lê como expressão regular e mostra outros.
func parsePolicy(out, name string) (string, error) {
	inside := false
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.HasPrefix(line, " ") {
			if inside {
				break
			}
			inside = line == name+":"
			continue
		}
		if v, ok := strings.CutPrefix(line, "  Candidate: "); ok && inside {
			if v == "(none)" {
				return "", nil
			}
			return v, nil
		}
	}
	if inside {
		return "", errors.New("o apt-cache não disse a candidata")
	}
	return "", nil
}

// InstallPackage não faz nada com o pacote que já está instalado.
func (p *platform) InstallPackage(ctx context.Context, name string) error {
	st, err := p.Package(ctx, name)
	if err != nil || st.Installed {
		return err
	}
	return p.install(ctx, name)
}

// install instala name, que passou pelo checkPackage e não está instalado. O
// nome exato é conferido antes: sem ele, o apt-get install leria "nginx+" como
// o nginx e "libc6.dev" como expressão regular.
func (p *platform) install(ctx context.Context, name string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range services() {
		if s.pkg == name { // instalar o pacote já sobe o serviço
			if err := p.checkPort(ctx, s); err != nil {
				return err
			}
		}
	}
	if err := p.update(ctx); err != nil {
		return err
	}
	version, err := p.candidate(ctx, name)
	if err != nil {
		return err
	}
	if version == "" {
		return fmt.Errorf("o apt não tem para instalar um pacote com o nome exato %q: confira o nome e os repositórios", name)
	}
	// O pacote removido pode ter deixado uma configuração que a pessoa editou, e o
	// dpkg pararia para perguntar, sem terminal: fica a dela.
	what, call := "instalar o pacote "+name, root(aptLimit, "DEBIAN_FRONTEND=noninteractive",
		"apt-get", "install", "-y", "--no-install-recommends",
		"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "--", name)
	res, err := p.exec.Run(ctx, call)
	// Só a recusa do apt fecha o stderr com a frase: a dita por um pacote vem antes
	// de um "E: Sub-process".
	said := strings.Split(strings.TrimSpace(string(res.Stderr)), "\n")
	if err != nil || res.Code != 100 || !strings.HasPrefix(said[len(said)-1], "E: dpkg was interrupted") {
		return failure(what, call, res, err)
	}
	// O apt recusa tudo até o dpkg acabar o que parou no meio: uma vez só, com as
	// opções de cima, porque o pacote pode ser da pessoa (ADR 0028, item 2).
	fix := root(aptLimit, "DEBIAN_FRONTEND=noninteractive", "dpkg", "--force-confdef", "--force-confold", "--configure", "-a")
	done := "o dpkg foi consertado, e o pacote não entrou"
	res, err = p.exec.Run(ctx, fix)
	if bad := failure(what+": o dpkg parou no meio de outra instalação: consertar o dpkg", fix, res, err); bad != nil {
		if done = bad.Error() + "; rode sudo dpkg --configure -a e repita"; err != nil {
			return fmt.Errorf("%w; rode sudo dpkg --configure -a e repita", bad)
		}
	} // o código de erro pode ser de um pacote que só a repetição completa
	if _, err := p.run(ctx, what, call); err != nil {
		return partial(done, err)
	}
	return nil
}

func (p *platform) RefreshPackages(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.update(ctx)
}

// update baixa as listas uma vez por execução; a que falhou é tentada de novo
// no próximo pacote. Quem chama segura p.mu.
func (p *platform) update(ctx context.Context) error {
	if p.updated {
		return nil
	}
	// Sem --error-on=any, o apt sai 0 com a rede fora do ar e as listas velhas.
	_, err := p.run(ctx, "atualizar as listas do apt",
		root(aptLimit, "DEBIAN_FRONTEND=noninteractive", "apt-get", "update", "--error-on=any"))
	p.updated = err == nil
	return err
}
