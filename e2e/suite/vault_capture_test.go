//go:build e2e

package suite

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// vaultLine é uma linha do .env com o segredo do e2e e um fim que a distingue.
func vaultLine(key, end string) string {
	return key + "=\"" + vaultSentinel + " " + end + "\"\n"
}

// caseVaultRoundTrip leva ao cofre o que uma pessoa mudou no .env e o que ela digitou no
// editor, e o traz a uma máquina nova, byte a byte (A4). Depois, os três caminhos em que
// a captura publicaria, sem perguntar, um valor que esta máquina nunca aplicou.
func caseVaultRoundTrip(t *testing.T, env suiteEnv) {
	t.Helper()
	v := newTeamVault(t, env)
	a := v.at(t, env, "pessoa", "")
	a.starts()
	mine := "# do time\nAPP_NAME=outro\n" + vaultLine("SENHA", "nova") + vaultLine("TOKEN", "novo")
	writeText(t, a.path(".env"), mine, 0o600)
	extra := filepath.Join(v.root, "do-editor")
	writeText(t, extra, vaultLine("DO_EDITOR", "digitado"), 0o600)
	editor := filepath.Join(v.root, "editor.sh")
	writeText(t, editor, "#!/bin/sh\ncat '"+extra+"' >> \"$1\"\n", 0o755)
	a.typed(domain.ExitOK, editor, "capture", "--commit", "--push")

	b := v.fresh(t, env, "maquina-nova", v.identity, "")
	b.run(domain.ExitOK, "project", "add", b.project)
	mustVaultItem(t, b.run(domain.ExitOK, "install"), domain.ItemOK, "true")
	want := filepath.Join(v.root, "esperado")
	writeText(t, want, mine+vaultLine("DO_EDITOR", "digitado"), 0o600)
	must(t, "cmp", want, b.path(".env"))
	edited := mine + vaultLine("DO_EDITOR", "da maquina nova")
	writeText(t, b.path(".env"), edited, 0o600)
	mustVaultItem(t, b.run(domain.ExitOK, "install"), domain.ItemWarn, "false")
	b.wants(".env", edited)
	if it := b.vault(domain.ExitOK, "list").item(vaultProject + "/env"); it.Data["state"] != "editado" {
		t.Errorf("o vault list diz %q, quer editado", it.Data["state"])
	}
	b.plain("list")
	b.vault(domain.ExitOK, "apply", "--force")
	must(t, "cmp", want, b.path(".env"))

	allowed := []string{v.env, extra, want, a.path(".env"), b.path(".env"), b.backups()}
	for name, lose := range map[string]func(*testing.T, suiteEnv, teamVault) []string{
		"o_que_o_apply_manteve": loseKept, "a_gravacao_que_falhou": loseFailed, "o_arquivo_do_glob": loseGlob,
	} {
		t.Run(name, func(t *testing.T) { allowed = append(allowed, lose(t, env, v)...) })
	}
	v.clean(t, allowed...)
}

// loseKept: a chave que a pessoa já tinha, e que o cofre passou a ter com outro valor. O
// apply a mantém, e isso não é a pessoa ter mudado o do cofre, nem depois de um edit.
func loseKept(t *testing.T, env suiteEnv, v teamVault) []string {
	t.Helper()
	p := v.fresh(t, env, "manteve", v.identity, "")
	p.starts()
	mine := readText(t, p.path(".env")) + vaultLine("CHAVE", "daqui")
	writeText(t, p.path(".env"), mine, 0o600)

	other := v.at(t, env, "pessoa", "")
	other.vault(domain.ExitOK, "apply")
	writeText(t, other.path(".env"), readText(t, other.path(".env"))+vaultLine("CHAVE", "do time"), 0o600)
	other.vault(domain.ExitOK, "capture", "--commit", "--push")

	p.vault(domain.ExitOK, "apply")
	p.wants(".env", mine)
	p.refused(domain.ItemAction, "CHAVE")
	p.typed(domain.ExitOK, "true", "edit")
	p.refused(domain.ItemAction, "CHAVE")
	return []string{p.path(".env"), other.path(".env")}
}

// loseFailed: o apply --force que falha na gravação deixa só a intenção no registro. O
// destino ainda tem o valor de antes, que nunca foi do cofre.
func loseFailed(t *testing.T, env suiteEnv, v teamVault) []string {
	t.Helper()
	p := v.fresh(t, env, "falhou", v.identity, "")
	mine := vaultLine("SENHA", "de antes")
	writeText(t, p.path(".env"), mine, 0o600)
	p.starts()
	chmod := func(mode os.FileMode) {
		if err := os.Chmod(p.project, mode); err != nil {
			t.Fatal(err)
		}
	}
	chmod(0o500)
	t.Cleanup(func() { chmod(0o755) }) // senão a pasta do caso não sai
	p.vault(domain.ExitFail, "apply", "--force")
	chmod(0o755)
	p.wants(".env", mine)
	p.refused(domain.ItemAction, "SENHA")
	return []string{p.path(".env"), p.backups()}
}

// loseGlob: o arquivo que já estava na pasta de um glob, diferente do que o cofre tem.
// O apply grava os outros e não o dá por aplicado.
func loseGlob(t *testing.T, env suiteEnv, v teamVault) []string {
	t.Helper()
	p := v.fresh(t, env, "glob", v.identity, vaultKit)
	mine := vaultSentinel + " de antes\n"
	writeText(t, p.path("certs/a.pem"), mine, 0o600)
	p.starts()
	p.wants("certs/a.pem", mine)
	p.wants("certs/b.pem", "b do time\n")
	p.refused(domain.ItemAction, "certs/a.pem")
	return []string{p.path(".env"), p.path("certs/a.pem")}
}

// caseVaultCapture são duas capturas que não podem terminar no cofre: a que não chegou ao
// remoto e a de uma chave pessoal.
func caseVaultCapture(t *testing.T, env suiteEnv) {
	t.Helper()
	v := newTeamVault(t, env)
	allowed := []string{v.env}
	t.Run("commit_que_nao_chegou", func(t *testing.T) { captureUnsent(t, env, v) })
	t.Run("chave_de_pessoa", func(t *testing.T) { allowed = append(allowed, capturePersonal(t, env, v)...) })
	v.clean(t, allowed...)
}

// captureUnsent: a pessoa apaga uma chave e captura sem enviar, e o clone volta ao remoto.
// A chave não volta ao .env, e a captura seguinte ainda a tira do cofre.
func captureUnsent(t *testing.T, env suiteEnv, v teamVault) {
	t.Helper()
	a := v.at(t, env, "pessoa", "")
	a.starts()
	const mine = "# do time\nAPP_NAME=fixture\n"
	writeText(t, a.path(".env"), mine, 0o600)
	before := v.head(t)
	a.vault(domain.ExitOK, "capture", "--commit")
	if v.head(t) != before || a.git("log", "--oneline", "@{upstream}..HEAD") == "" {
		t.Fatal("o commit não ficou só no clone")
	}
	a.git("reset", "-q", "--hard", "@{upstream}")
	a.vault(domain.ExitOK, "apply")
	a.wants(".env", mine)
	a.vault(domain.ExitOK, "capture", "--commit", "--push")
	b := v.fresh(t, env, "depois", v.identity, "")
	b.vault(domain.ExitOK, "apply")
	b.wants(".env", mine)
}

// capturePersonal: na pasta de um glob, o arquivo com nome de chave SSH é recusado sem ter
// chave dentro, e a chave, com um nome qualquer. Cada arquivo só cai na regra dele. Que
// nada fica no clone nem num temporário quem confere é o clean do caso.
func capturePersonal(t *testing.T, env suiteEnv, v teamVault) []string {
	t.Helper()
	d := v.fresh(t, env, "chave", v.identity, vaultKit)
	d.starts()
	// Montada aos pedaços, e com conteúdo falso: nada no repositório parece uma chave.
	const kind = "OPENSSH " + "PRIVATE KEY"
	allowed := []string{d.path(".env")}
	for _, c := range []struct{ rule, name, text, why string }{
		{"pelo_nome", "certs/id_ed25519", vaultSentinel + "\n", "certs/id_ed25519 foi recusado só pelo nome"},
		{"pelo_conteudo", "certs/deploy.pem", "-----BEGIN " + kind + "-----\n" + vaultSentinel + "\n-----END " + kind + "-----\n",
			"certs/deploy.pem tem a chave privada de uma pessoa (SSH)"},
	} {
		allowed = append(allowed, d.path(c.name))
		t.Run(c.rule, func(t *testing.T) {
			d := d
			d.t = t
			writeText(t, d.path(c.name), c.text, 0o600)
			d.refused(domain.ItemFail, c.why)
		})
		if err := os.Remove(d.path(c.name)); err != nil {
			t.Fatal(err)
		}
	}
	return allowed
}
