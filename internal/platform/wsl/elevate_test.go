package wsl

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

// Quando a pessoa não aceita, não é falha: o erro diz o que falta, o Linux fica,
// o registro dela sai limpo, o mesmo comando não insiste e o seguinte completa.
func TestSemAceite(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	grants := func(code int, err error) func(m *machine) {
		return func(m *machine) { m.onGrant = func(grant) (int, error) { return code, err } }
	}
	const install = "administrador install"
	for name, c := range map[string]struct {
		change func(m *machine)
		want   string
		ran    []string
	}{
		"recusado":     {grants(3, nil), "recusado", []string{"lê", install}},
		"demorou":      {grants(4, nil), "5 minutos", []string{"lê", install}},
		"limite":       {grants(0, host.ErrLimit), "5 minutos", []string{"lê", install, "limpa"}},
		"sem_terminal": {func(m *machine) { m.write(statFile, noTerm) }, "terminal", []string{"lê"}},
		"stat_curto":   {func(m *machine) { m.write(statFile, "1 (x) S") }, "terminal", []string{"lê"}},
		"sem_stat":     {func(m *machine) { checkErr(m.t, m.disk.Remove(statFile)) }, "terminal", []string{"lê"}},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)
			c.change(m)
			p := m.process()
			err := p.TrustCA(ctx, ca)
			if !errors.Is(err, host.ErrNoRoot) || !strings.Contains(err.Error(), c.want) ||
				!strings.Contains(err.Error(), "falta confiar na CA") || !strings.Contains(err.Error(), "rode devstack install de novo") {
				t.Errorf("%v", err)
			}
			m.want(name, c.ran...)
			if yes, err := m.linux.CATrusted(ctx, ca); err != nil || !yes || len(m.roots) != 0 {
				t.Errorf("linux %v %v, windows %q", yes, err, m.roots)
			}
			if err := p.EditHosts(ctx, []string{"a.test"}, nil); !errors.Is(err, host.ErrNoRoot) {
				t.Errorf("nomes no mesmo comando: %v", err)
			}
			m.want(name+", insistiu", "lê")
			m.onGrant = nil
			m.write(statFile, withTerm)
			checkErr(t, m.process().TrustCA(ctx, ca))
			m.want(name+", de novo", "lê", install)
		})
	}
}

// O que rodou e falhou é falha, com o texto do log; sem o id deste pedido, nada é
// sucesso.
func TestResultadoDaElevacao(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	const none = "não deixou resultado"
	for name, c := range map[string]struct {
		setup func(id string) string
		want  string
	}{
		"falhou":         {func(id string) string { return "CA x confiada\nerro: há pasta\x1b[2J\u202e dentro\nEXIT=1 " + id }, "falhou: CA x confiada | erro: há pasta[2J dentro;"},
		"falhou_longo":   {func(id string) string { return strings.Repeat("é", 600) + "fim\nEXIT=1 " + id }, "falhou: …" + strings.Repeat("é", 497) + "fim;"},
		"de_outro":       {func(string) string { return "EXIT=0 outro" }, none},
		"nenhum":         {func(string) string { return "" }, none},
		"no_meio":        {func(id string) string { return "EXIT=0 " + id + "\nEXIT=0 outro" }, none},
		"id_maior":       {func(id string) string { return "EXIT=0 x" + id }, none},
		"sem_efeito":     {func(id string) string { return "EXIT=0 " + id }, "não ficou como o pedido"},
		"falhou_de_novo": {func(id string) string { return "EXIT=0 outro\nEXIT=1 " + id }, "falhou"},
	} {
		m := newMachine(t)
		m.onGrant = func(g grant) (int, error) { m.setup = c.setup(g.id); return 0, nil }
		err := m.process().TrustCA(ctx, ca)
		if err == nil || errors.Is(err, host.ErrNoRoot) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		m.want(name, "lê", "administrador install")
	}
	b := newBox(t)
	b.write(statFile, withTerm)
	b.answer(map[string]any{"setup": nil})
	if err := b.full().TrustCA(ctx, ca); err == nil || !strings.Contains(err.Error(), "não deixou ler o resultado") {
		t.Errorf("ilegível: %v", err)
	}
	m := newMachine(t)
	m.onGrant = func(grant) (int, error) { return 5, nil }
	if err := m.process().TrustCA(ctx, ca); err == nil || errors.Is(err, host.ErrNoRoot) || !strings.Contains(err.Error(), "código 5") {
		t.Errorf("código 5: %v", err)
	}
}

// O pedido que parou no meio não deixa nada no registro; o que um devstack morto
// deixou, o seguinte troca e tira.
func TestQuedaNoMeio(t *testing.T) {
	ca, _ := testCA(t)
	m := newMachine(t)
	ctx, cancel := context.WithCancel(context.Background())
	m.onGrant = func(grant) (int, error) { cancel(); return 0, ctx.Err() }
	if err := m.process().TrustCA(ctx, ca); !errors.Is(err, context.Canceled) || errors.Is(err, host.ErrNoRoot) {
		t.Errorf("interrompido: %v", err)
	}
	m.want("interrompido", "lê", "administrador install", "limpa")
	m.onGrant = nil
	for _, name := range []string{"setup", "sync", "ca"} {
		m.person[name] = "de um devstack que morreu"
	}
	checkErr(t, m.process().TrustCA(context.Background(), ca))
	m.want("o seguinte", "lê", "administrador install")
}

// Só entra na linha elevada o que casa uma forma fechada.
func TestLinhaElevada(t *testing.T) {
	good := []string{sid, modeInstall, newID()}
	line, err := elevatedLine(good[0], good[1], good[2], []byte("x"))
	checkErr(t, err)
	shell := `"C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe" `
	if n := len(shell + line); n > maxCommandLine {
		t.Errorf("a linha tem %d caracteres", n)
	}
	if strings.Count(line, `"`) != 2 || !strings.HasSuffix(line, " '"+digest([]byte("x"))+`'"`) {
		t.Errorf("fim da linha: %q", line[len(line)-80:])
	}
	for i := range good {
		for _, bad := range []string{"", good[i] + "'", good[i] + `"`, good[i] + ";", good[i] + "$x", good[i] + " ", good[i] + "\n", good[i] + "ã", "' + '" + good[i]} {
			v := append([]string{}, good...)
			v[i] = bad
			if line, err := elevatedLine(v[0], v[1], v[2], nil); err == nil || line != "" {
				t.Errorf("aceitou %q", bad)
			}
		}
	}
}

// Nenhum valor chega à linha de comando das chamadas: o texto é um dos três de
// sempre, e o que muda vai pela entrada, em base64. O nome da conta, com aspas,
// ";", "$" e acento, não vai a lugar nenhum.
func TestDadosForaDaLinha(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	m := newMachine(t) // o Run recusa outro script, e o process traz a conta hostil
	rec := &recorder{Exec: m}
	p := New(m.linux, host.Ports{FS: m.disk, Exec: rec, Data: `/home/jo'ão"; $(x)`, Home: `/home/jo'ão"; $(x)`})
	checkErr(t, p.TrustCA(ctx, ca))
	checkErr(t, p.EditHosts(ctx, []string{"a.test"}, nil))
	for _, c := range rec.calls {
		for i := range len(c.Stdin) {
			if b := c.Stdin[i]; b != '\n' && (b < ' ' || b > '~') {
				t.Fatalf("byte 0x%02x na entrada", b)
			}
		}
		if all := strings.Join(c.Argv, " ") + string(c.Stdin); strings.ContainsAny(all, `'";$ã`) {
			t.Error("um valor foi cru")
		}
	}
	for value := range m.person {
		if strings.Contains(m.person[value], "jo'") {
			t.Errorf("a conta foi parar em %s", value)
		}
	}
	b := newBox(t)
	b.write(statFile, withTerm)
	b.answer(map[string]any{"sid": `S-1-5-21'; x "$y" ã`})
	if err := b.full().TrustCA(ctx, ca); err == nil || len(b.calls) != 1 {
		t.Errorf("SID hostil: %v, %d chamadas", err, len(b.calls))
	}
}

type recorder struct {
	host.Exec
	calls []host.Call
}

func (r *recorder) Run(ctx context.Context, c host.Call) (host.Result, error) {
	r.calls = append(r.calls, c)
	return r.Exec.Run(ctx, c)
}
