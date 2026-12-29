//go:build e2e

package suite

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// caseSiteLock parte da máquina nova: sem lista do apt, sem nada do devstack, e
// com a pasta pessoal fechada para os outros. Deixa a fixture instalada e
// registrada, que é o que os casos seguintes esperam.
func caseSiteLock(t *testing.T, env suiteEnv) {
	t.Helper()
	mustBeNew(t)
	siteFromZero(t, env)
}

// siteFromZero vai do projeto por registrar ao cadeado, num install só, e confere
// que o seguinte não muda nada.
func siteFromZero(t *testing.T, env suiteEnv) {
	t.Helper()
	hosts := readText(t, "/etc/hosts")

	register(t, env)
	mustInstall(t, env, "máquina nova")

	// A chave apt. O acl, que só o site pede, o cadeado prova.
	if _, err := exec.LookPath("zip"); err != nil {
		t.Errorf("o install não pôs o pacote da chave apt: %v", err)
	}
	checkSiteUp(t)
	checkRedirect(t)
	checkListen(t)
	checkHostsOutside(t, hosts)
	mustSettled(t, env)
}

// mustBeNew confere a partida: sem ela, o caso não provaria a pasta pessoal
// fechada, as listas vazias nem os pacotes: o zip, que a fixture declara, e o acl,
// que ela não declara e o site pede.
func mustBeNew(t *testing.T) {
	t.Helper()
	st, err := os.Stat(home())
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o750 {
		t.Fatalf("a pasta pessoal nasceu %o, quer 750", st.Mode().Perm())
	}
	if code, _, _ := runCmd(t, "sudo", "-n", "-u", "www-data", "ls", fixtureDir()); code == 0 {
		t.Fatal("o www-data já entra na fixture antes do install")
	}
	if _, out, _ := runCmd(t, "apt-cache", "policy", "redis-server"); strings.Contains(out, "Candidate: ") {
		t.Fatalf("as listas do apt não estão vazias:\n%s", out)
	}
	for _, name := range []string{"zip", "getfacl", "setfacl"} {
		if at, err := exec.LookPath(name); err == nil {
			t.Fatalf("a máquina já tem o %s", at)
		}
	}
}

// curl devolve o corpo e, na última linha, o que format pedir. Para o site do
// devstack, nunca leva --cacert nem -k: quem confia na CA é o sistema.
func curl(t *testing.T, format, url string, more ...string) string {
	t.Helper()
	args := append([]string{"-sS", "--max-time", "20", "-w", "\n" + format, url}, more...)
	code, out, errb := runCmd(t, "curl", args...)
	if code == 0 {
		return out
	}
	// O install já disse que está pronto: responder só depois também é falha. O
	// laço só serve para dizer qual das duas é.
	begin := time.Now()
	for time.Since(begin) < 10*time.Second {
		if again, _, _ := runCmd(t, "curl", args...); again == 0 {
			t.Fatalf("curl %s: código %d logo depois do install, e só %s depois passou; stderr %q",
				url, code, time.Since(begin).Round(time.Millisecond), errb)
		}
	}
	t.Fatalf("curl %s: código %d, também 10 s depois; stderr %q", url, code, errb)
	return ""
}

func checkSiteUp(t *testing.T) {
	t.Helper()
	out := curl(t, "%{http_code} %{http_version} %{ssl_verify_result}", "https://"+siteName)
	if !strings.Contains(out, siteText) || !strings.HasSuffix(out, "\n200 2 0") {
		t.Fatalf("https://%s respondeu:\n%s\nquer o index.html, com 200, HTTP/2 e certificado aceito", siteName, out)
	}
}

func checkRedirect(t *testing.T) {
	t.Helper()
	out := curl(t, "%{http_code} %{redirect_url}", "http://"+siteName+"/a?b=c")
	if !strings.HasSuffix(out, "\n301 https://"+siteName+"/a?b=c") {
		t.Fatalf("http://%s respondeu:\n%s\nquer 301 para o https", siteName, out)
	}
}

// checkListen confere que o site escuta em todos os endereços, para os sites da
// pessoa continuarem valendo (ADR 0028, item 3), e que, por um endereço que não é
// o 127.0.0.1, como o pedido da rede, ele não entrega nada do projeto.
func checkListen(t *testing.T) {
	t.Helper()
	for _, port := range []string{"443", "80"} {
		out := must(t, "ss", "-Hltn4", "sport", "=", ":"+port)
		var got []string
		for line := range strings.Lines(out) {
			if f := strings.Fields(line); len(f) > 3 {
				got = append(got, f[3])
			}
		}
		if want := []string{"0.0.0.0:" + port}; !slices.Equal(got, want) {
			t.Errorf("em IPv4, a %s escuta em %q, quer %q", port, got, want)
		}
	}
	ip := machineIP(t)
	for _, c := range []struct{ scheme, port, code string }{{"https", "443", "403"}, {"http", "80", "301"}} {
		out := curl(t, "%{http_code} %{remote_ip}", c.scheme+"://"+siteName+"/", "--resolve", siteName+":"+c.port+":"+ip)
		if !strings.HasSuffix(out, "\n"+c.code+" "+ip) || strings.Contains(out, siteText) {
			t.Errorf("%s por %s respondeu:\n%s\nquer %s, sem o conteúdo do projeto", c.scheme, ip, out, c.code)
		}
	}
}

// machineIP é o endereço IPv4 da máquina na rede. O pedido a ele sai dele mesmo,
// e não do 127.0.0.1.
func machineIP(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
			return n.IP.String()
		}
	}
	t.Fatalf("a máquina não tem endereço IPv4 fora do 127.0.0.1: %v", addrs)
	return ""
}

// checkHostsOutside confere que só o bloco do devstack entrou no /etc/hosts.
func checkHostsOutside(t *testing.T, before string) {
	t.Helper()
	block := "# devstack:begin\n127.0.0.1 " + siteName + "\n# devstack:end\n"
	if got := readText(t, "/etc/hosts"); got != before+block {
		t.Errorf("/etc/hosts = %q, quer o de antes (%q) e o bloco no fim", got, before)
	}
}

// caseOtherSites confere que os sites que não são do devstack continuam
// respondendo pelo nome deles: um da pessoa, que escuta na 80 de todos os
// endereços, como os exemplos do nginx, e o padrão do Ubuntu. O pedido vai por
// IPv4, que é o de um nome no /etc/hosts. O da pessoa sai no fim: a máquina fica
// com a fixture instalada.
func caseOtherSites(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	const personal = "/etc/nginx/conf.d/e2e-pessoal.conf"
	sudoLater(t, "sh", "-c", "rm -f "+personal+" && "+nginxAgain)
	appendRoot(t, personal, `server { listen 80; server_name pessoal.localhost; return 200 "da pessoa"; }`)
	sudo(t, "nginx", "-t")
	restartNginx(t) // não o reload: aqui não interessa a troca

	if out := curl(t, "%{http_code}", "http://pessoal.localhost/", "-4"); out != "da pessoa\n200" {
		t.Errorf("o site da pessoa respondeu:\n%s\nquer o texto dele", out)
	}
	checkStockSite(t)
	checkRedirect(t)
	checkSiteUp(t)
}

// checkStockSite pede a página padrão do Ubuntu.
func checkStockSite(t *testing.T) {
	t.Helper()
	out := curl(t, "%{http_code}", "http://localhost/", "-4")
	if !strings.Contains(out, "<h1>Welcome to nginx!</h1>") || !strings.HasSuffix(out, "\n200") {
		t.Errorf("o site padrão do nginx respondeu:\n%s\nquer a página dele", out)
	}
}

// nginxAgain reinicia o nginx sem contar as partidas anteriores: o systemd
// recusa a sexta em 10 s.
const nginxAgain = "systemctl reset-failed nginx && systemctl restart nginx"

func restartNginx(t *testing.T) {
	t.Helper()
	sudo(t, "sh", "-c", nginxAgain)
}

// caseDefaultServer tira o site padrão do Ubuntu, que é o único default_server:
// o da pessoa tem de responder por IP e por localhost, na 80 e na 443, com o do
// devstack ao lado. O padrão volta no fim: a máquina fica com a fixture instalada.
func caseDefaultServer(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	const personal, stock, aside = "/etc/nginx/sites-enabled/meu-site", "/etc/nginx/sites-enabled/default", "/root/e2e-default"
	const pair = "/etc/nginx/e2e-meu-site"
	sudoLater(t, "sh", "-c", "rm -f "+personal+" "+pair+".crt "+pair+".key && mv "+aside+" "+stock+" && "+nginxAgain)
	cert := filepath.Join(t.TempDir(), "meu.crt")
	must(t, "openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes",
		"-keyout", cert+".key", "-out", cert, "-days", "1", "-subj", "/CN=localhost",
		"-addext", "subjectAltName=DNS:localhost,IP:127.0.0.1")
	sudo(t, "cp", cert, pair+".crt")
	sudo(t, "cp", cert+".key", pair+".key")
	sudo(t, "mv", stock, aside)
	appendRoot(t, personal, "server { listen 80; listen 443 ssl; server_name pessoal.localhost; ssl_certificate "+
		pair+".crt; ssl_certificate_key "+pair+`.key; return 200 "da pessoa"; }`)
	restartNginx(t)
	for _, url := range []string{"http://127.0.0.1/", "http://localhost/", "https://127.0.0.1/", "https://localhost/"} {
		if out := curl(t, "%{http_code}", url, "-4", "--cacert", cert); out != "da pessoa\n200" {
			t.Errorf("%s respondeu:\n%s\nquer o site da pessoa", url, out)
		}
	}
	checkRedirect(t)
	checkSiteUp(t)
}
