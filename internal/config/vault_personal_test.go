package config_test

import (
	"strings"
	"testing"
)

// O que é de uma pessoa, ou a CA desta máquina, é recusado pelo caminho em qualquer tipo e
// caixa, com a regra e a saída; a chave de aplicação e o que só parece passam.
func TestLoadVaultPersonal(t *testing.T) {
	const folder, name, claude, ca = "passa por .ssh, .gnupg ou .claude", "nome de chave privada SSH", "credencial do Claude", "chave da CA do devstack"
	for _, c := range []struct{ kind, path, says string }{
		{"file", ".ssh/config", folder}, {"json", "~/.ssh/a.json", folder}, {"env-file", "a/.SSH/.env", folder}, {"glob", ".ssh/*", folder},
		{"file", "x/../.s\u017fh/a", folder}, // o ſ é s num disco sem caixa
		{"file", ".gnupg/secring.gpg", folder}, {"glob", "a/.GnuPG/*", folder}, {"file", ".gnupg", folder},
		{"file", ".claude/settings.json", folder}, {"json", "~/.Claude/.credentials.json", folder},
		{"file", ".credentials.json", claude}, {"json", "~/a/.Credentials.JSON", claude}, {"glob", "a/.cred*", claude}, {"glob", "a/.*.json", claude},
		{"file", "id_rsa", name}, {"file", "chaves/ID_ed25519", name}, {"file", "id_xmss.json", name}, {"env-file", "id_a", name}, {"json", "~/id_a", name},
		{"glob", "chaves/id_*", name}, {"file", "id_rsa.pub.bak", name}, {"file", "id_rsa.pem", name},
		{"file", ".local/share/devstack/ca/ca.key", ca}, {"json", "~/x/DevStack/CA/ca.KEY", ca}, {"file", "devstack/ca/ca.pem", ca},
		{"glob", "devstack/ca/*", ca}, {"glob", "devstack/ca/ca.k*", ca},

		{"file", "certs/banco.pem", ""}, {"file", "certs/app.key", ""}, {"file", "certs/ca.pem", ""}, {"glob", "certs/*.pem", ""}, {"glob", "certs/*", ""},
		{"file", "id_rsa.pub", ""}, {"glob", "chaves/id_*.pub", ""}, {"file", "id_a/b", ""}, {"file", "valid_a", ""}, {"file", "id.pem", ""}, {"file", "id_mapping.json", ""}, {"file", "id_token.key", ""}, {"glob", "id_*.json", ""},
		{"file", "ssh/config", ""}, {"file", ".sshx/a", ""}, {"file", "claude/a", ""}, {"file", "credentials.json", ""}, {"glob", "a/*.json", ""}, {"glob", ".env.*", ""},
		{"file", "devstack/ca/ca.crt", ""}, {"file", "meudevstack/ca/a.key", ""}, {"file", "ca/ca.key", ""}, {"file", "devstack/ca/b/a.key", ""},
	} {
		rest := map[bool]string{true: "key = \"k\"\n"}[c.kind == "json"]
		_, got := load(vaultHead + vaultItem("i", c.kind, c.path, rest))
		if c.says == "" {
			if len(got) != 0 {
				t.Errorf("%s %q: problemas = %+v", c.kind, c.path, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Key != "vault.items.i.path" || !strings.Contains(got[0].Message, c.says) ||
			!strings.Contains(got[0].Message, "nunca entra no cofre: tire o item") {
			t.Errorf("%s %q: problemas = %+v, quero %q", c.kind, c.path, got, c.says)
		}
	}
}
