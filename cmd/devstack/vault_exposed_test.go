package main

import (
	"os"
	"strings"
	"testing"
)

// O status e o check dizem o motivo certo: conteúdo atrasado, permissão aberta, ou os
// dois. O estado do JSON continua o mesmo, e o apply resolve.
func TestBinarioMotivoDoAtraso(t *testing.T) {
	const late, open = "o destino não tem o que o cofre tem", "outros usuários podem ler"
	for name, c := range map[string]struct {
		behind bool
		mode   os.FileMode
		says   []string
		not    []string
	}{
		"igual e fechado":    {false, 0o600, nil, []string{late, open}},
		"igual e aberto":     {false, 0o644, []string{"tem o que o cofre tem, mas", open, "devstack vault apply", "chmod 600"}, []string{late}},
		"atrasado e fechado": {true, 0o600, []string{late}, []string{open}},
		"atrasado e aberto":  {true, 0o644, []string{late, open, "devstack vault apply"}, []string{"tem o que o cofre tem, mas"}},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesk(t, "A="+valueSentinel+"\n")
			if c.behind {
				d.publish(t, "A=2\n")
				d.mustRefresh(t)
			}
			if err := os.Chmod(d.dir+"/.env", c.mode); err != nil {
				t.Fatal(err)
			}
			state, wantCode := "atrasado", 1
			if c.says == nil {
				state, wantCode = "aplicado", 0
			}
			code, items := d.both(t, "vault", "status")
			it := items[envID]
			if code != 0 || it.Data["state"] != state {
				t.Errorf("status: %d %+v", code, it)
			}
			_, text, _ := d.run(t, d.dir, "vault", "status")
			said := map[string]string{"status": text, "status --json": it.Detail + it.Hint}
			code, items = d.both(t, "check")
			if it = items["vault-item/"+envID]; code != wantCode {
				t.Errorf("check: %d %+v", code, it)
			}
			// O check diz o conteúdo atrasado com source="mudou", e só ele.
			said["check"] = strings.ReplaceAll(it.Detail, `source="mudou"`, late)
			for from, text := range said {
				for _, want := range c.says {
					if !strings.Contains(text, want) {
						t.Errorf("%s = %q, falta %q", from, text, want)
					}
				}
				for _, not := range c.not {
					if strings.Contains(text, not) {
						t.Errorf("%s = %q, e não é %q", from, text, not)
					}
				}
			}
			if code, _ := d.both(t, "vault", "apply"); code != 0 || mode(t, d.dir+"/.env") != 0o600 {
				t.Errorf("apply: %d %v", code, mode(t, d.dir+"/.env"))
			}
			if _, state := d.shown(t, "status"); state != "aplicado" {
				t.Errorf("depois do apply: %q", state)
			}
		})
	}
}
