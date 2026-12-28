//go:build e2e

package suite

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

const killTries = 20

// caseInterrupted mata o install e roda outro. Cada parte começa sem estado
// gravado: senão a origem viria do install de um caso anterior. Deixa a fixture
// instalada; o redis é outro, vazio.
func caseInterrupted(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	good := readText(t, siteConf)

	forget := func() {
		if err := os.RemoveAll(stateDir()); err != nil {
			t.Fatal(err)
		}
		register(t, env)
	}
	killDuring(t, env, redisRef, func() {
		sudo(t, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "purge", "-y", "redis-server")
		forget()
	}, func() bool {
		// O apt sobe o redis ainda no meio da instalação: só vale depois dele.
		answer, err := pingRedis()
		return err == nil && answer == "+PONG\r\n" && !running("apt-get")
	})
	resume(t, env, redisRef, domain.OriginCreated)
	mustPing(t)

	drift := func() {
		appendRoot(t, siteConf, "# mudado à mão")
		forget()
	}
	killDuring(t, env, siteRef, drift, func() bool {
		now, err := os.ReadFile(siteConf)
		return err == nil && string(now) == good
	})
	resume(t, env, siteRef, domain.OriginAdopted)
	checkSiteUp(t)

	killDuring(t, env, siteRef, drift, func() bool { return len(keysInData(t)) != 0 })
	if len(keysInData(t)) == 0 {
		t.Error("o install morreu com a chave na pasta de dados, e ela não está lá: o caso não prova a limpeza")
	}
	resume(t, env, siteRef, domain.OriginAdopted)
	checkSiteUp(t)
}

// killDuring prepara a máquina e mata o install quando a ação de ref está no
// journal sem fim e now diz sim. Quando a ação acaba antes do sinal, tenta de
// novo.
func killDuring(t *testing.T, env suiteEnv, ref string, prepare func(), now func() bool) {
	t.Helper()
	for try := 1; try <= killTries; try++ {
		prepare()
		cmd := exec.Command(env.binary, "install", "--json")
		var out strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &out
		cmd.WaitDelay = time.Second
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{})
		go func() {
			_ = cmd.Wait() // só o fim interessa: o código é o do sinal
			close(ended)
		}()
		if killWhen(t, cmd, ended, func() bool { return open(ref) && now() }) && open(ref) {
			t.Logf("%s: morto na tentativa %d", ref, try)
			return
		}
		t.Logf("%s: tentativa %d sem acertar o instante\n%s", ref, try, out.String())
	}
	t.Fatalf("%s: em %d tentativas, o install nunca morreu com a ação aberta", ref, killTries)
}

// killWhen manda o SIGKILL assim que now diz sim. Falso: o install acabou antes.
func killWhen(t *testing.T, cmd *exec.Cmd, ended <-chan struct{}, now func() bool) bool {
	t.Helper()
	limit := time.After(installWait)
	for {
		select {
		case <-ended:
			return false
		case <-limit:
			_ = cmd.Process.Kill()
			t.Fatal("o install não acabou no prazo")
		default:
		}
		if now() {
			_ = cmd.Process.Kill()
			<-ended
			return true
		}
		time.Sleep(time.Millisecond)
	}
}

// open diz se a última ação do recurso está no journal sem o fim. Sem journal,
// ou no meio da troca dele, não está.
func open(ref string) bool {
	var doc struct {
		Entries []struct{ Kind, Resource, Stage string }
	}
	data, err := os.ReadFile(filepath.Join(stateDir(), "journal.json"))
	if err != nil || json.Unmarshal(data, &doc) != nil {
		return false
	}
	for _, e := range doc.Entries {
		if e.Kind+"/"+e.Resource == ref && e.Stage == "open" {
			return true
		}
	}
	return false
}

func running(program string) bool { return len(findPIDs(program)) != 0 }

// resume roda o install depois da morte: ele sai 0, dá a origem certa e não
// deixa chave nem temporário para trás.
func resume(t *testing.T, env suiteEnv, ref string, want domain.Origin) {
	t.Helper()
	mustInstall(t, env, "depois da morte em "+ref)
	if got := originOf(t, ref); got != want {
		t.Errorf("a origem de %s é %q, quer %q", ref, got, want)
	}
	if open(ref) {
		t.Errorf("a ação de %s continua aberta no journal", ref)
	}
	if left := sudo(t, "find", "/etc/devstack/.novo", "-mindepth", "1"); left != "" {
		t.Errorf("sobrou na pasta de root:\n%s", left)
	}
	if left := sudo(t, "find", "/etc/devstack", "-name", "*.pendente"); left != "" {
		t.Errorf("sobrou a marca do site:\n%s", left)
	}
	if left := keysInData(t); len(left) != 0 {
		t.Errorf("sobrou chave de site na pasta de dados: %q", left)
	}
	mustSettled(t, env)
}

func originOf(t *testing.T, ref string) domain.Origin {
	t.Helper()
	var doc struct {
		Origins []struct {
			Kind, ID string
			Origin   domain.Origin
		}
	}
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(stateDir(), "origins.json"))), &doc); err != nil {
		t.Fatal(err)
	}
	for _, o := range doc.Origins {
		if o.Kind+"/"+o.ID == ref {
			return o.Origin
		}
	}
	t.Fatalf("%s sem origem gravada", ref)
	return domain.OriginAdopted
}

// keysInData são os arquivos temporários com uma chave dentro. O que some
// durante a leitura não conta.
func keysInData(t *testing.T) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dataDir(), "tmp", "*"))
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := filepath.Glob(filepath.Join(dataDir(), "tmp", ".*"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, name := range append(names, hidden...) {
		if data, err := os.ReadFile(name); err == nil && strings.Contains(string(data), "PRIVATE KEY") {
			out = append(out, name)
		}
	}
	return out
}
