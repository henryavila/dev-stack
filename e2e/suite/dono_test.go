//go:build e2e

package suite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// containerDonoCases são os casos do usuário com sudo sem senha (ADR 0028,
// item 4). O bootstrap tem a rodada dele: ele enche as listas do apt, e o
// site_com_cadeado parte delas vazias.
func containerDonoCases(round string) []e2eCase {
	if round == roundBootstrap {
		return []e2eCase{
			{name: "bootstrap_ate_o_cadeado", run: caseBootstrap, consumers: []string{"app-a-site"}, limit: bootstrapSiteWait},
			{name: "bootstrap_sha_trocado", run: caseBootstrapSHA, limit: bootstrapSHAWait},
		}
	}
	return []e2eCase{
		{name: "fixture_validate", run: caseFixtureValidate},
		{name: "site_com_cadeado", run: caseSiteLock, consumers: []string{"app-a-site"}},
		{name: "redis_responde", run: caseRedis, consumers: []string{"app-a-redis"}},
		{name: "mise_num_shell_novo", run: caseNodeNewShell, consumers: []string{"app-a-node"}},
		{name: "check_nao_muda_o_host", run: caseCheckReadOnly, consumers: []string{"app-a-check"}},
		{name: "cache_do_mise", run: caseMiseCache, consumers: []string{"app-a-check"}},
		{name: "install_interrompido", run: caseInterrupted, consumers: []string{"app-a-redis", "app-a-site"}},
		{name: "install_cortado_no_apt", run: caseCutApt, consumers: []string{"app-a-redis"}},
		{name: "chave_nunca_exposta", run: caseKeyHidden, consumers: []string{"app-a-site"}},
		{name: "outros_sites_do_nginx", run: caseOtherSites, consumers: []string{"app-a-site"}},
		{name: "servidor_padrao", run: caseDefaultServer, consumers: []string{"app-a-site"}},
		{name: "nginx_reprova_o_site", run: caseNginxRefuses, consumers: []string{"app-a-site"}},
		{name: "pasta_pessoal_fechada_de_novo", run: caseHomeShut, consumers: []string{"app-a-site"}},
		{name: "ca_trocada", run: caseNewCA, consumers: []string{"app-a-site"}},
		{name: "reload_recusado", run: caseReloadRefused, consumers: []string{"app-a-site"}},
		{name: "umask_fechada", run: caseUmask, consumers: []string{"app-a-site", "app-a-redis"}},
		{name: "root_cancelado", run: caseRootCancel},
		{name: "cofre_aplica", run: caseVaultApply, consumers: []string{"app-a-cofre"}},
		{name: "cofre_ida_e_volta", run: caseVaultRoundTrip, consumers: []string{"app-a-cofre"}},
		{name: "cofre_captura", run: caseVaultCapture, consumers: []string{"app-a-cofre"}},
		{name: "cofre_remove_pessoa", run: caseVaultRemove, consumers: []string{"app-a-cofre"}},
		{name: "cofre_recuperacao", run: caseVaultRecovery, consumers: []string{"app-a-cofre"}},
		// Por último: tira o nginx da máquina.
		{name: "porta_443_ocupada", run: casePortTaken, consumers: []string{"app-a-site"}},
	}
}

func containerDonoLimit(round string) time.Duration {
	if round == roundBootstrap {
		return bootstrapLimit
	}
	return donoLimit
}

// caseFixtureValidate confere o que os casos de instalação vão precisar: o
// usuário tem sudo sem senha, e o projeto-fixture é válido e sem aviso. Aviso
// sai como item a mais, como o de um mise.toml que discorda do devstack.toml.
func caseFixtureValidate(t *testing.T, env suiteEnv) {
	t.Helper()
	code, out, errb := runCmd(t, "sudo", "-n", "true")
	if code != 0 {
		t.Fatalf("sudo -n true: código %d, stdout %q, stderr %q", code, out, errb)
	}
	// escolha do executor: o run.sh copia a fixture para $HOME/fixture.
	project := filepath.Join(os.Getenv("HOME"), "fixture")
	code, out, errb = runCmd(t, env.binary, "validate", "--project", project, "--json")
	if code != int(domain.ExitOK) {
		t.Fatalf("validate: código %d, stdout %q, stderr %q", code, out, errb)
	}
	var doc envelope
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("validate: saída não é JSON: %v\n%s", err, out)
	}
	if len(doc.Items) != 1 || doc.Items[0].State != domain.ItemOK || doc.Items[0].Data["project"] != "fixture-a" {
		t.Fatalf("validate: itens = %+v, quer só o projeto fixture-a em %q", doc.Items, domain.ItemOK)
	}
}
