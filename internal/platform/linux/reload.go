package linux

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

const (
	nginxPID   = "/run/nginx.pid"
	nginxLog   = "/var/log/nginx/error.log"
	swapLimit  = 15 * time.Second
	swapPeriod = 20 * time.Millisecond
)

// testNginx confere tudo o que está no disco, de todos os sites.
func (p *platform) testNginx(ctx context.Context) error {
	_, err := p.run(ctx, "conferir a configuração do nginx", root(fileLimit, "nginx", "-t"))
	return err
}

// reload só roda depois do testNginx. O systemctl volta antes de o nginx trocar
// os processos, e o pedido seguinte ainda poderia receber o certificado
// anterior: por isso espera os antigos pararem de aceitar conexão, o que numa
// troca leva menos de um segundo. O antigo que passa do prazo é a recusa, que o
// systemctl não conta: o nginx não conseguiu abrir uma porta, por exemplo. O que
// não dá para ler e o cancelamento não são erro.
func (p *platform) reload(ctx context.Context) error {
	old := p.nginxWorkers()
	if _, err := p.run(ctx, "recarregar o nginx", root(serviceLimit, "systemctl", "reload", "nginx")); err != nil {
		return err
	}
	end := p.clock.Now().Add(swapLimit)
	for slices.ContainsFunc(old, p.accepting) && ctx.Err() == nil && p.clock.Now().Before(end) {
		p.pause(swapPeriod)
	}
	if ctx.Err() == nil && slices.ContainsFunc(old, p.accepting) {
		return errors.New("o nginx não passou para a configuração nova: veja o motivo em " + nginxLog +
			", rode sudo systemctl restart nginx e repita")
	}
	return nil
}

// nginxWorkers são os filhos do processo principal; nenhum, se não dá para ler.
func (p *platform) nginxWorkers() []string {
	data, err := p.files.ReadFile(nginxPID)
	if err != nil {
		return nil
	}
	pid := strings.TrimSpace(string(data))
	children, err := p.files.ReadFile("/proc/" + pid + "/task/" + pid + "/children")
	if err != nil {
		return nil
	}
	return strings.Fields(string(children))
}

// accepting diz se pid é, com certeza, um processo do nginx que aceita conexão. O que
// está saindo troca o próprio nome e fecha as escutas, e pode durar muito, com
// uma conexão aberta. O que não dá para ler não conta.
func (p *platform) accepting(pid string) bool {
	name, err := p.files.ReadFile("/proc/" + pid + "/cmdline")
	return err == nil && strings.HasPrefix(string(name), "nginx: worker process") && !strings.Contains(string(name), "is shutting down")
}
