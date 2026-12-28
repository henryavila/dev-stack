//go:build e2e

package suite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// caseKeyHidden olha a chave do site sem root, em laço, enquanto o install a
// grava, e o modo dos temporários na pasta de dados. A máquina fica com a fixture
// instalada.
func caseKeyHidden(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	const writes = 10
	stop, seen := make(chan struct{}), make(chan string, 1)
	looks := 0
	go func() {
		defer close(seen)
		for {
			select {
			case <-stop:
				return
			default:
			}
			looks++
			if name := readableKey(); name != "" {
				seen <- name
				return
			}
		}
	}()
	for n := range writes {
		appendRoot(t, siteConf, "# mudado à mão")
		if got := mustInstall(t, env, "site mudado").item(siteRef).Data["changed"]; got != "true" {
			t.Errorf("o site mudado à mão não foi gravado de novo: changed=%q", got)
		}
		select {
		case name := <-seen:
			t.Fatalf("na gravação %d, outro usuário podia ler %s", n+1, name)
		default:
		}
	}
	close(stop)
	if name, ok := <-seen; ok {
		t.Errorf("outro usuário podia ler %s", name)
	}
	t.Logf("%d gravações, %d olhadas", writes, looks)
	if got := strings.TrimSpace(sudo(t, "stat", "-c", "%a:%U:%G", siteKey)); got != "600:root:root" {
		t.Errorf("a chave do site ficou %s, quer 600:root:root", got)
	}
}

// readableKey tenta abrir a chave no lugar final e o que estiver na pasta em que
// a cópia de root espera. O temporário é da pessoa, que sempre o lê: dele, conta o
// modo.
func readableKey() string {
	temps := filepath.Join(dataDir(), "tmp")
	if entries, err := os.ReadDir(temps); err == nil {
		for _, e := range entries {
			if info, err := e.Info(); err == nil && info.Mode().Perm()&0o077 != 0 {
				return filepath.Join(temps, e.Name())
			}
		}
	}
	names := []string{siteKey}
	const staged = "/etc/devstack/.novo"
	if entries, err := os.ReadDir(staged); err == nil {
		for _, e := range entries {
			names = append(names, filepath.Join(staged, e.Name()))
		}
	}
	for _, name := range names {
		if f, err := os.Open(name); err == nil {
			_ = f.Close()
			return name
		}
	}
	return ""
}

// caseNginxRefuses quebra o nginx por fora do devstack. O install que falha repõe
// o conjunto anterior inteiro: com o nginx consertado, ele sobe com o que está no
// disco, antes de outro install. A máquina fica com a fixture instalada.
func caseNginxRefuses(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	const broken = "/etc/nginx/conf.d/e2e-quebrado.conf"
	sudoLater(t, "rm", "-f", broken)
	appendRoot(t, siteConf, "# mudado à mão")
	appendRoot(t, broken, "diretiva_que_nao_existe;")
	mine, cert, key := readText(t, siteConf), readText(t, siteCert), keySum(t)

	detail := devstack(t, env, "install").mustFail(t, "install com o nginx reprovando", siteRef)
	if !strings.Contains(detail, "diretiva_que_nao_existe") {
		t.Errorf("a falha não traz o que o nginx disse: %s", detail)
	}
	if readText(t, siteConf) != mine || readText(t, siteCert) != cert {
		t.Error("o .conf ou o certificado de antes não voltou")
	}
	if keySum(t) != key {
		t.Error("a chave de antes não voltou")
	}
	checkSiteUp(t)

	sudo(t, "rm", "-f", broken)
	sudo(t, "nginx", "-t")
	restartNginx(t)
	checkSiteUp(t)
	checkStockSite(t)
	mustInstall(t, env, "nginx consertado")
	checkSiteUp(t)
	mustSettled(t, env)
}

// caseReloadRefused prende a 127.0.0.1:443 num site da pessoa: no reload, o nginx
// que está no ar não consegue abrir a 0.0.0.0:443 do devstack, e o systemctl diz
// que deu certo. O install tem de falhar, também na segunda vez, e passar depois
// do restart que ele pede. O caso só pede o site no ar depois de tirar o da
// pessoa: enquanto ele está lá, o nginx lhe entrega todo pedido ao 127.0.0.1:443,
// também o do nome do devstack. A máquina fica com a fixture instalada.
func caseReloadRefused(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	const personal, pair = "/etc/nginx/conf.d/e2e-preso.conf", "/etc/nginx/e2e-preso"
	const drop = "rm -f " + personal + " " + pair + ".crt " + pair + ".key && " + nginxAgain
	sudoLater(t, "sh", "-c", drop)
	sudo(t, "cp", siteCert, pair+".crt")
	sudo(t, "cp", siteKey, pair+".key")
	sudo(t, "rm", siteConf)
	appendRoot(t, personal, "server { listen 127.0.0.1:443 ssl; server_name preso.localhost; ssl_certificate "+
		pair+".crt; ssl_certificate_key "+pair+".key; return 200 preso; }")
	restartNginx(t)

	for _, when := range []string{"primeira vez", "de novo, sem o restart"} {
		detail := devstack(t, env, "install").mustFail(t, "install com a 443 presa, "+when, siteRef)
		if !strings.Contains(detail, "não passou para a configuração nova") || !strings.Contains(detail, "systemctl restart nginx") {
			t.Errorf("%s: a falha não diz o que houve nem o que fazer: %s", when, detail)
		}
	}
	restartNginx(t)
	mustInstall(t, env, "depois do restart")
	mustSettled(t, env)
	sudo(t, "sh", "-c", drop)
	checkSiteUp(t)
}

// keySum é o hash da chave do site: o conteúdo dela não sai do disco.
func keySum(t *testing.T) string {
	t.Helper()
	sum, _, _ := strings.Cut(sudo(t, "sha256sum", siteKey), " ")
	return sum
}

// caseHomeShut fecha a pasta pessoal como a pessoa faria. O chmod corta a
// máscara da ACL: a entrada do servidor web continua escrita e deixa de valer. O
// install a reabre, e a máquina fica com a fixture instalada.
func caseHomeShut(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	must(t, "chmod", "700", home())
	acl := must(t, "getfacl", "-cp", home())
	if !strings.Contains(acl, "user:www-data:--x\t") || !strings.Contains(acl, "#effective:---") {
		t.Fatalf("o chmod não cortou a entrada do www-data pela máscara:\n%s", acl)
	}
	devstack(t, env, "check", "--project", fixtureDir()).mustFail(t, "check com a pasta fechada", siteRef)
	mustInstall(t, env, "pasta fechada")
	checkSiteUp(t)
	mustSettled(t, env)
	if code, _, _ := runCmd(t, "sudo", "-n", "-u", "www-data", "ls", home()); code == 0 {
		t.Error("o www-data lista a pasta pessoal: a travessia deu mais do que o x")
	}
}

// caseNewCA perde a chave da CA. O install faz outra, tira a confiança da
// anterior e troca o certificado do site. Repete a troca porque o que se confere
// é o primeiro pedido depois do install, com o nginx acabando de recarregar. A
// máquina fica com a fixture instalada, com outra CA.
func caseNewCA(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	crt, key := filepath.Join(dataDir(), "ca", "ca.crt"), filepath.Join(dataDir(), "ca", "ca.key")
	checkCALimits(t, crt, key)
	for range 10 {
		old := strings.TrimSpace(readText(t, crt))
		if !strings.Contains(readText(t, caBundle), old) {
			t.Fatal("a CA não está entre as do sistema antes da troca")
		}
		if err := os.Remove(key); err != nil {
			t.Fatal(err)
		}
		mustInstall(t, env, "CA sem chave")
		checkSiteUp(t)
		bundle := readText(t, caBundle)
		if strings.Contains(bundle, old) {
			t.Error("o sistema ainda confia na CA anterior")
		}
		if !strings.Contains(bundle, strings.TrimSpace(readText(t, crt))) {
			t.Error("o sistema não confia na CA nova")
		}
	}
	mustSettled(t, env)
}

// checkCALimits assina com a chave da CA, como quem a roubou, e confere com o
// openssl que ela só vale para .test.
func checkCALimits(t *testing.T, crt, key string) {
	t.Helper()
	for san, good := range map[string]bool{"DNS:a.test": true, "DNS:exemplo.com": false, "IP:127.0.0.1": false} {
		leaf := filepath.Join(t.TempDir(), "leaf.crt")
		must(t, "openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes",
			"-keyout", leaf+".key", "-out", leaf, "-days", "1", "-subj", "/O=e2e", "-CA", crt, "-CAkey", key,
			"-addext", "subjectAltName="+san, "-addext", "basicConstraints=critical,CA:FALSE")
		code, out, errb := runCmd(t, "openssl", "verify", "-CAfile", crt, leaf)
		if (code == 0) != good {
			t.Errorf("openssl verify de %s: código %d, quer aceito=%v\n%s%s", san, code, good, out, errb)
		}
		if !good && !strings.Contains(out+errb, "subtree violation") {
			t.Errorf("openssl verify de %s recusou por outro motivo:\n%s%s", san, out, errb)
		}
	}
}

// caseUmask instala o redis, a CA e o site do zero com a umask 077, e com as
// listas do apt vazias. A CA sem chave é refeita. A máquina fica com a fixture
// instalada, com outra CA.
func caseUmask(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	sudo(t, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "purge", "-y", "redis-server")
	sudo(t, "sh", "-c", `rm -rf /var/lib/apt/lists/* "$@"`, "sh", "/etc/devstack", siteConf)
	ca := filepath.Join(dataDir(), "ca")
	old := readText(t, filepath.Join(ca, "ca.crt"))
	if err := os.Remove(filepath.Join(ca, "ca.key")); err != nil {
		t.Fatal(err)
	}
	code, out, errb := runCmdTimeout(t, installWait, "sh", "-c", `umask 077 && exec "$0" install --json`, env.binary)
	if r := readReport(t, "install com umask 077", code, out, errb); r.code != int(domain.ExitOK) {
		t.Fatalf("install com umask 077: código %d\n%s", r.code, r.raw)
	}
	if readText(t, filepath.Join(ca, "ca.crt")) == old {
		t.Error("a CA não nasceu de novo; não prova nada dela")
	}
	for name, want := range map[string]string{
		"/etc/devstack": "755:root", "/etc/devstack/.novo": "700:root", "/etc/devstack/sites": "755:root",
		caBundle: "644:root", "/usr/local/share/ca-certificates/devstack-local.crt": "644:root",
		filepath.Join(ca, "ca.crt"): "644:dono", filepath.Join(ca, "ca.key"): "600:dono",
	} {
		if got := strings.TrimSpace(sudo(t, "stat", "-c", "%a:%U", name)); got != want {
			t.Errorf("%s nasceu %s, quer %s", name, got, want)
		}
	}
	mustPing(t)
	checkSiteUp(t)
	mustSettled(t, env)
}

// casePortTaken tira o nginx, sem purgar, com a configuração dele editada, e põe
// outro programa na 443. No fim o nginx volta: a máquina fica com a fixture
// instalada.
func casePortTaken(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	const unit, main = "e2e-porta-443", "/etc/nginx/nginx.conf"
	appendRoot(t, main, "# da pessoa")
	edited := readText(t, main)
	sudo(t, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "remove", "-y", "nginx", "nginx-common")
	sudo(t, "systemd-run", "--collect", "--unit", unit, "openssl", "s_server", "-nocert", "-accept", "443")
	t.Cleanup(func() { _, _, _ = runCmd(t, "sudo", "-n", "systemctl", "stop", unit) })
	waitPort(t, unit)

	detail := devstack(t, env, "install").mustFail(t, "install com a 443 ocupada", "service/nginx")
	if !strings.Contains(detail, `"openssl"`) || !strings.Contains(detail, "443") {
		t.Errorf("a falha não cita a porta e o programa: %s", detail)
	}
	if _, out, _ := runCmd(t, "dpkg-query", "-W", "-f=${db:Status-Status}", "nginx"); out == "installed" {
		t.Error("o nginx foi instalado com a porta ocupada")
	}

	sudo(t, "systemctl", "stop", unit)
	mustInstall(t, env, "porta livre")
	if readText(t, main) != edited {
		t.Error("a configuração do nginx que a pessoa editou mudou na reinstalação")
	}
	checkSiteUp(t)
}

// waitPort espera a 443 ser do programa posto ali, e não do nginx que sai.
func waitPort(t *testing.T, unit string) {
	t.Helper()
	owners := ""
	for range 50 {
		owners = sudo(t, "ss", "-Hltnp", "sport", "=", ":443")
		if strings.Contains(owners, `"openssl"`) && !strings.Contains(owners, `"nginx"`) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	_, log, _ := runCmd(t, "sudo", "-n", "journalctl", "-b", "--no-pager", "-n", "20", "-u", unit)
	t.Fatalf("a 443 não ficou com o programa; está com %q\n%s", owners, log)
}
