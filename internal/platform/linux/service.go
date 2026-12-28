package linux

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

// service é uma linha da tabela fechada do ADR 0028, item 2.
type service struct {
	id, pkg, unit string
	port          string // porta que outro programa não pode ter; "" é nenhuma
	process       string // nome do processo que pode estar nela
}

func services() []service {
	return []service{
		{id: "nginx", pkg: "nginx", unit: "nginx.service", port: "443", process: "nginx"},
		{id: "redis", pkg: "redis-server", unit: "redis-server.service"},
	}
}

func lookupService(id string) (service, error) {
	for _, s := range services() {
		if s.id == id {
			return s, nil
		}
	}
	return service{}, fmt.Errorf("serviço desconhecido: %q", id)
}

func unitCall(unit string) host.Call {
	return query(queryLimit, "systemctl", "show", unit, "--property=LoadState,UnitFileState,ActiveState")
}

// Service dá a candidata só do que não está instalado. Instalado é o pacote: a
// unit posta à mão, sem ele, não conta.
func (r *reader) Service(ctx context.Context, id string) (host.ServiceState, error) {
	s, err := lookupService(id)
	if err := cmp.Or(ctx.Err(), err); err != nil {
		return host.ServiceState{}, err
	}
	enabled, active, err := r.unit(ctx, s.unit)
	if err != nil {
		return host.ServiceState{}, err
	}
	pkg, err := r.Package(ctx, s.pkg)
	if err != nil {
		return host.ServiceState{}, err
	}
	if !pkg.Installed {
		version, err := r.candidate(ctx, s.pkg)
		return host.ServiceState{Candidate: version}, err
	}
	return host.ServiceState{Installed: true, Enabled: enabled, Active: active, Version: pkg.Version}, nil
}

func (r *reader) unit(ctx context.Context, unit string) (enabled, active bool, err error) {
	what, c := "consultar o serviço "+unit, unitCall(unit)
	res, err := r.observe(ctx, c)
	if err := failure(what, c, res, err); err != nil {
		return false, false, err
	}
	enabled, active, err = parseUnit(string(res.Stdout))
	if err != nil {
		return false, false, fmt.Errorf("%s: %w", what, err)
	}
	return enabled, active, nil
}

// parseUnit lê a saída do systemctl show. A unit que não existe traz
// LoadState=not-found e as outras duas chaves; chave que falta é erro.
func parseUnit(out string) (enabled, active bool, err error) {
	props := map[string]string{}
	for line := range strings.SplitSeq(out, "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			props[key] = value
		}
	}
	for _, key := range []string{"LoadState", "UnitFileState", "ActiveState"} {
		if _, ok := props[key]; !ok {
			return false, false, fmt.Errorf("o systemctl não disse %s", key)
		}
	}
	// No meio de um reload, o serviço continua atendendo.
	up := []string{"active", "reloading", "refreshing"}
	return props["UnitFileState"] == "enabled", slices.Contains(up, props["ActiveState"]), nil
}

func (p *platform) InstallService(ctx context.Context, id string) error {
	s, err := lookupService(id)
	if err := cmp.Or(ctx.Err(), err); err != nil {
		return err
	}
	st, err := p.Package(ctx, s.pkg)
	if err != nil {
		return err
	}
	if st.Installed {
		return p.start(ctx, s)
	}
	if err := p.install(ctx, s.pkg); err != nil {
		return err
	}
	err = p.enable(ctx, s)
	if errors.Is(err, host.ErrNoRoot) {
		// ErrNoRoot diz que nada mudou (ADR 0010), e o pacote já entrou.
		return fmt.Errorf("o pacote %s foi instalado, mas falta %s", s.pkg, err.Error())
	}
	return err
}

func (p *platform) StartService(ctx context.Context, id string) error {
	s, err := p.installedService(ctx, id)
	if err != nil {
		return err
	}
	return p.start(ctx, s)
}

// RemoveService pode repetir: parar o que já está parado não é erro.
func (p *platform) RemoveService(ctx context.Context, id string) error {
	s, err := p.installedService(ctx, id)
	if err != nil {
		return err
	}
	_, err = p.run(ctx, "parar o serviço "+s.id, root(serviceLimit, "systemctl", "disable", "--now", s.unit))
	return err
}

// installedService recusa o id desconhecido e o serviço sem o pacote.
func (p *platform) installedService(ctx context.Context, id string) (service, error) {
	s, err := lookupService(id)
	if err := cmp.Or(ctx.Err(), err); err != nil {
		return service{}, err
	}
	st, err := p.Package(ctx, s.pkg)
	if err != nil {
		return service{}, err
	}
	if !st.Installed {
		return service{}, fmt.Errorf("o serviço %s não está instalado", id)
	}
	return s, nil
}

func (p *platform) start(ctx context.Context, s service) error {
	if err := p.checkPort(ctx, s); err != nil {
		return err
	}
	return p.enable(ctx, s)
}

func (p *platform) enable(ctx context.Context, s service) error {
	_, err := p.run(ctx, "subir o serviço "+s.id, root(serviceLimit, "systemctl", "enable", "--now", s.unit))
	return err
}

// checkPort recusa a porta do serviço quando quem escuta nela é outro. Só root
// vê o nome do processo dos outros usuários.
func (p *platform) checkPort(ctx context.Context, s service) error {
	if s.port == "" {
		return nil
	}
	out, err := p.run(ctx, "conferir a porta "+s.port,
		root(queryLimit, "ss", "-Hltnp", "sport", "=", ":"+s.port))
	if err != nil {
		return err
	}
	return checkOwners(out, s)
}

// checkOwners lê uma linha por escuta, com os processos em
// users:(("nome",pid=1,fd=2)). A escuta sem processo é de fora deste sistema.
func checkOwners(out string, s service) error {
	owner := regexp.MustCompile(`\("([^"]*)",pid=\d+,fd=\d+\)`)
	for line := range strings.Lines(out) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		found := owner.FindAllStringSubmatch(line, -1)
		if len(found) == 0 {
			return fmt.Errorf("a porta %s está ocupada por um programa de fora deste sistema (outra distro do WSL ou um container): pare-o e repita", s.port)
		}
		for _, m := range found {
			if m[1] != s.process {
				return fmt.Errorf("a porta %s está ocupada por %q: pare esse programa e repita", s.port, clean(m[1]))
			}
		}
	}
	return nil
}
