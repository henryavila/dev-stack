//go:build e2e

package suite

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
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

	killDuring(t, env, redisRef, func() {
		purgeRedis(t)
		forget(t, env)
	}, func() bool {
		// O apt sobe o redis ainda no meio da instalação: só vale depois dele.
		answer, err := pingRedis()
		return err == nil && answer == "+PONG\r\n" && !running("apt-get")
	})
	resume(t, env, redisRef, domain.OriginCreated)
	mustPing(t)

	drift := func() {
		appendRoot(t, siteConf, "# mudado à mão")
		forget(t, env)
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

func purgeRedis(t *testing.T) {
	t.Helper()
	sudo(t, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "purge", "-y", "redis-server", "redis-tools")
}

// forget apaga o estado gravado e registra a fixture de novo.
func forget(t *testing.T, env suiteEnv) {
	t.Helper()
	if err := os.RemoveAll(stateDir()); err != nil {
		t.Fatal(err)
	}
	register(t, env)
}

// killDuring prepara a máquina e mata o install quando a ação de ref está no
// journal sem fim e now diz sim. Quando a ação acaba antes do sinal, tenta de
// novo.
func killDuring(t *testing.T, env suiteEnv, ref string, prepare func(), now func() bool) {
	t.Helper()
	signalDuring(t, env, syscall.SIGKILL, ref, prepare, now)
	if !open(ref) {
		t.Fatalf("%s: o install morreu, e a ação não ficou aberta no journal", ref)
	}
}

func signalDuring(t *testing.T, env suiteEnv, sig syscall.Signal, ref string, prepare func(), now func() bool) {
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
		hit := signalWhen(t, cmd, sig, ended, func() bool { return open(ref) && now() })
		if hit && (sig != syscall.SIGKILL || open(ref)) {
			t.Logf("%s: %v na tentativa %d\n%s", ref, sig, try, out.String())
			return
		}
		t.Logf("%s: tentativa %d sem acertar o instante\n%s", ref, try, out.String())
	}
	t.Fatalf("%s: em %d tentativas, o sinal nunca chegou com a ação aberta", ref, killTries)
}

// signalWhen manda o sinal assim que now diz sim, e espera o install acabar.
// Falso: o install acabou antes.
func signalWhen(t *testing.T, cmd *exec.Cmd, sig syscall.Signal, ended <-chan struct{}, now func() bool) bool {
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
			_ = cmd.Process.Signal(sig)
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

// caseCutApt interrompe o install com o dpkg no meio da instalação do redis. Com
// o SIGTERM, o install espera o apt acabar. Com o SIGKILL, o apt e o dpkg morrem
// também, como numa queda da máquina, com os pacotes desempacotados e não
// configurados. O install seguinte conserta (ADR 0010: "não há comando de
// reparo"). A máquina fica com a fixture instalada.
//
// Na última parte, a morte vem antes, no meio do desempacotamento. Ali o apt
// recusa tudo até um dpkg --configure -a, e quem o roda é o install (ADR 0028).
func caseCutApt(t *testing.T, env suiteEnv) {
	t.Helper()
	unpacking := func() bool { return running("--unpack") }
	// O redis é pequeno: com esta pausa no fim de cada chamada, o dpkg ainda
	// trabalha bem depois do sinal, como num pacote grande.
	const slow, pause = "/etc/dpkg/dpkg.cfg.d/e2e-lento", "sleep 12"
	sudoLater(t, "rm", "-f", slow)
	prepare := func() {
		sudo(t, "rm", "-f", slow)
		purgeRedis(t)
		forget(t, env)
		appendRoot(t, slow, "post-invoke="+pause)
	}
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		t.Run(sig.String(), func(t *testing.T) {
			// A partida conserta o que a parte anterior deixou pela metade.
			sudo(t, "rm", "-f", slow)
			sudo(t, "env", "DEBIAN_FRONTEND=noninteractive", "dpkg", "--configure", "-a")
			ready(t, env)
			signalDuring(t, env, sig, redisRef, prepare, unpacking)
			t.Logf("dpkg vivo na saída do install: --unpack %v, --configure %v; apt-get %v",
				running("--unpack"), running("--configure"), running("apt-get"))
			if sig == syscall.SIGKILL {
				killApt(t, pause)
			} else if len(aptPIDs()) != 0 {
				t.Fatal("o install soltou a trava e saiu com o apt ainda trabalhando")
			}
			sudo(t, "rm", "-f", slow)
			mustInstall(t, env, "apt cortado")
			if half := audit(t); half != "" {
				t.Errorf("depois do install, há pacote pela metade:\n%s", half)
			}
			mustPing(t)
			mustSettled(t, env)
		})
	}
	t.Run("unpacking", func(t *testing.T) {
		// Se o install não consertar, a falha fica neste caso, e não nos seguintes.
		sudoLater(t, "env", "DEBIAN_FRONTEND=noninteractive", "dpkg", "--configure", "-a")
		sudo(t, "rm", "-f", slow)
		ready(t, env)
		purgeRedis(t)
		forget(t, env)
		cutUnpack(t, env)
		mustInstall(t, env, "dpkg cortado ao desempacotar")
		if half := audit(t); half != "" {
			t.Errorf("depois do install, há pacote pela metade:\n%s", half)
		}
		mustPing(t)
		mustSettled(t, env)
	})
}

// cutUnpack roda o install e mata o dpkg e o apt com a anotação do dpkg aberta.
// Confere que o próprio apt passou a recusar: sem isso, não prova nada.
func cutUnpack(t *testing.T, env suiteEnv) {
	t.Helper()
	killer := exec.Command("sudo", "-n", "--", "timeout", "120", "sh", "-c", `while :; do
		for f in /var/lib/dpkg/updates/[0-9]*; do
			[ -e "$f" ] && { kill -KILL $(pidof dpkg) $(pidof apt-get); exit 0; }
		done
	done`)
	if err := killer.Start(); err != nil {
		t.Fatal(err)
	}
	r := devstack(t, env, "install")
	// O código não conta: ele já acabou, se acertou.
	_, _, _ = runCmd(t, "sudo", "-n", "--", "kill", strconv.Itoa(killer.Process.Pid))
	_ = killer.Wait()
	if r.code != int(domain.ExitFail) {
		t.Fatalf("install com o dpkg morto: código %d, quer %d\n%s", r.code, domain.ExitFail, r.raw)
	}
	code, _, errb := runCmd(t, "sudo", "-n", "--", "env", "LC_ALL=C", "apt-get", "check")
	if code != 100 || !strings.Contains(errb, "E: dpkg was interrupted") {
		t.Fatalf("depois da morte, o apt não recusa (código %d, stderr %q); não prova nada", code, errb)
	}
	t.Logf("o apt recusa: %s\ndpkg --audit:\n%s", errb, audit(t))
}

// aptPIDs são os processos do apt e do dpkg, com o sudo e o timeout deles.
func aptPIDs() []string {
	return slices.Concat(findPIDs("apt-get"), findPIDs("--unpack"), findPIDs("--configure"))
}

// killApt espera o dpkg chegar à pausa depois de desempacotar e mata tudo ali.
func killApt(t *testing.T, pause string) {
	t.Helper()
	limit := time.Now().Add(30 * time.Second)
	for !running(pause) || !running("--unpack") {
		if len(aptPIDs()) == 0 || time.Now().After(limit) {
			t.Fatal("o apt acabou, ou passaram 30 s, sem o dpkg parar depois de desempacotar; não prova nada")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for pids := aptPIDs(); len(pids) != 0; pids = aptPIDs() {
		if time.Now().After(limit) {
			t.Fatalf("o apt e o dpkg não morreram: %v", pids)
		}
		// O código não conta: um deles pode ter acabado antes do sinal.
		_, _, _ = runCmd(t, "sudo", append([]string{"-n", "--", "kill", "-KILL"}, pids...)...)
		time.Sleep(10 * time.Millisecond)
	}
	half := audit(t)
	if half == "" {
		t.Fatal("depois da morte do dpkg, nenhum pacote está pela metade; não prova nada")
	}
	t.Logf("dpkg --audit:\n%s", half)
}

// audit é o que o dpkg diz dos pacotes pela metade; "" é nenhum. Sem root, com
// outro dpkg rodando, ele recusa responder.
func audit(t *testing.T) string {
	t.Helper()
	code, out, errb := runCmd(t, "sudo", "-n", "--", "dpkg", "--audit")
	if code > 1 || errb != "" {
		t.Fatalf("dpkg --audit: código %d, stderr %q", code, errb)
	}
	return strings.TrimSpace(out)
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
