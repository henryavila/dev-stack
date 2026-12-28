package wsl

import (
	"context"
	"encoding/pem"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

func derOf(t *testing.T, certPEM []byte) []byte {
	t.Helper()
	b, _ := pem.Decode(certPEM)
	if b == nil {
		t.Fatal("sem PEM")
	}
	return b.Bytes
}

// O primeiro install pede administrador uma vez, na CA; os nomes já acham a
// tarefa. O segundo não pede, e a troca de domínio também não.
func TestUmPedidoDeAdministrador(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	m := newMachine(t)
	p := m.process()
	checkErr(t, p.TrustCA(ctx, ca))
	m.want("CA", "lê", "administrador install")
	checkErr(t, p.EditHosts(ctx, []string{"b.test", "a.test"}, nil))
	m.want("nomes", "lê", "pede")
	m.hosts("nomes", []string{"a.test", "b.test"}, []string{"a.test", "b.test"})
	if yes, err := p.CATrusted(ctx, ca); err != nil || !yes {
		t.Errorf("CATrusted: %v %v", yes, err)
	}
	m.ran = nil
	p = m.process()
	checkErr(t, p.TrustCA(ctx, ca))
	checkErr(t, p.EditHosts(ctx, []string{"a.test"}, nil))
	m.want("de novo", "lê", "lê")
	checkErr(t, p.EditHosts(ctx, []string{"c.test"}, []string{"a.test"}))
	m.want("troca", "lê", "pede")
	m.hosts("troca", []string{"b.test", "c.test"}, []string{"b.test", "c.test"})
	if len(m.grants) != 1 || len(m.asked) != 2 || m.asked[0] == m.asked[1] {
		t.Errorf("%d pedidos de administrador, pedidos de nomes %q", len(m.grants), m.asked)
	}
}

// Cada falta eleva uma vez só, com tudo o que falta e nada além.
func TestQuandoEleva(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	der := derOf(t, ca)
	for name, c := range map[string]struct {
		change    func(m *machine)
		ran       []string
		withCA    bool
		hostsRuns []string
	}{
		"tudo_certo":      {func(*machine) {}, []string{"lê"}, false, []string{"lê", "pede"}},
		"tarefa_ocupada":  {func(m *machine) { m.status = status(beatNow, "outro", 2, "hosts preso") }, []string{"lê"}, false, []string{"lê", "pede"}},
		"pedido_recusado": {func(m *machine) { m.status = status(beatNow, "", 1, "recusado") }, []string{"lê"}, false, []string{"lê", "pede"}},
		"sem_tarefa":      {func(m *machine) { m.status = "" }, []string{"lê", "administrador install"}, false, nil},
		"heartbeat_velho": {func(m *machine) { m.status = status(beatOld, "x", 0, "") }, []string{"lê", "espera e lê", "administrador install"}, false, nil},
		"status_torto":    {func(m *machine) { m.status = "{}" }, []string{"lê", "espera e lê", "administrador install"}, false, nil},
		"acabou_de_acordar": {func(m *machine) {
			m.status = status(beatOld, "x", 0, "")
			m.onPause = func() { m.status = status(beatNow, "x", 0, "") }
		}, []string{"lê", "espera e lê"}, false, []string{"lê", "espera e lê", "pede"}},
		"script_velho":   {func(m *machine) { m.sync = digest([]byte("velho")) }, []string{"lê", "administrador install"}, false, nil},
		"sem_ca":         {func(m *machine) { m.roots = nil }, []string{"lê", "administrador install"}, true, []string{"lê", "pede"}},
		"sem_ca_e_velho": {func(m *machine) { m.roots, m.sync = nil, "" }, []string{"lê", "administrador install"}, true, nil},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t).ready(der)
			c.change(m)
			checkErr(t, m.process().TrustCA(ctx, ca))
			m.want("TrustCA", c.ran...)
			if len(m.grants) > 1 || (len(m.grants) == 1 && (m.grants[0].ca != "") != c.withCA) {
				t.Errorf("%+v", m.grants)
			}
			m = newMachine(t).ready(der)
			c.change(m)
			want := c.hostsRuns
			if want == nil {
				want = append(slices.Clone(c.ran), "pede")
			}
			checkErr(t, m.process().EditHosts(ctx, []string{"a.test"}, nil))
			m.want("EditHosts", want...)
			if len(m.grants) == 1 && m.grants[0].ca != "" {
				t.Error("o EditHosts mandou uma CA")
			}
		})
	}
}

// O que o Windows não deixou ler é erro, e não falta: nada eleva.
func TestIlegivelNaoEleva(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	for _, field := range []string{"sync", "status", "roots"} {
		b := newBox(t)
		b.write(statFile, withTerm)
		b.answer(map[string]any{field: nil})
		err := b.full().TrustCA(ctx, ca)
		if err == nil || isAction(err) || len(b.calls) != 1 {
			t.Errorf("%s: %v, %d chamadas", field, err, len(b.calls))
		}
	}
	b := newBox(t)
	b.write(statFile, withTerm)
	_, print := testCA(t)
	b.answer(map[string]any{"ca": nil, "roots": print + " " + strings.ToUpper(digest(derOf(t, ca)))})
	if err := b.full().UntrustCA(ctx, ca); err == nil || len(b.calls) != 1 {
		t.Errorf("UntrustCA: %v, %d chamadas", err, len(b.calls))
	}
}

// Só um lado pedido: os nomes sem a CA elevam sem ela, e a CA que vem depois, no
// mesmo comando, não pede de novo.
func TestSoOsNomes(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	m := newMachine(t)
	p := m.process()
	checkErr(t, p.EditHosts(ctx, []string{"a.test"}, nil))
	m.want("nomes", "lê", "administrador install", "pede")
	if err := p.TrustCA(ctx, ca); !waits(err) || !strings.Contains(err.Error(), "uma vez") {
		t.Errorf("CA no mesmo comando: %v", err)
	}
	m.want("CA", "lê")
	checkErr(t, m.process().TrustCA(ctx, ca))
	m.want("CA no seguinte", "lê", "administrador install")
	checkErr(t, m.process().EditHosts(ctx, nil, []string{"nunca.test"}))
	m.want("remoção já feita", "lê")
}

// A remoção que não tem o que tirar não pede administrador, ainda que a tarefa
// falte.
func TestRemocaoJaFeitaNaoEleva(t *testing.T) {
	m := newMachine(t)
	checkErr(t, m.process().EditHosts(context.Background(), nil, []string{"a.test"}))
	m.want("remoção", "lê")
}

// O WSL refez o /etc/hosts, sem o bloco: os nomes dos outros projetos vêm do
// Windows. O nome que só o Linux tem também chega lá.
func TestUniaoDosDoisLados(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t).ready(nil, "um.test", "dois.test", "Posto.À.Mão")
	p := m.process()
	checkErr(t, p.EditHosts(ctx, []string{"dois.test"}, nil))
	m.hosts("bloco apagado", []string{"dois.test", "um.test"}, []string{"dois.test", "um.test"})
	checkErr(t, p.EditHosts(ctx, nil, []string{"um.test"}))
	m.hosts("sai um", []string{"dois.test"}, []string{"dois.test"})
	checkErr(t, m.linux.EditHosts(ctx, []string{"tres.test"}, []string{"dois.test"}))
	checkErr(t, p.EditHosts(ctx, []string{"quatro.test"}, nil))
	all := []string{"dois.test", "quatro.test", "tres.test"}
	m.hosts("cada lado com um", all, all)
	checkErr(t, p.EditHosts(ctx, nil, all))
	m.hosts("sai tudo", nil, nil)
}

// Outra distro muda o bloco do Windows enquanto este comando espera: o pedido
// parte do que está lá agora, sem devolver o nome que sai e sem o que não vale.
func TestNomeDuranteAEspera(t *testing.T) {
	ctx := context.Background()
	asleep := func(m *machine) { m.status = status(beatOld, "x", 0, "") }
	wakes := func(m *machine, names ...string) {
		m.onPause = func() { m.names, m.status = names, status(beatNow, "x", 0, "") }
	}
	granted := func(m *machine, names ...string) {
		m.onGrant = func(g grant) (int, error) { m.names = names; return m.accept(g) }
	}
	const install = "administrador install"
	for name, c := range map[string]struct {
		change      func(m *machine)
		add, remove []string
		want        []string
		ran         []string
	}{
		"na_elevação": {func(m *machine) { m.status = ""; granted(m, "fica.test", "outra.test", "sai.test") },
			[]string{"a.test"}, []string{"sai.test"}, []string{"a.test", "fica.test", "outra.test"}, []string{"lê", install, "pede"}},
		"na_pausa": {func(m *machine) { asleep(m); wakes(m, "fica.test", "outra.test", "sai.test", "Posto.À.Mão") },
			[]string{"a.test"}, []string{"sai.test"}, []string{"a.test", "fica.test", "outra.test"}, []string{"lê", "espera e lê", "pede"}},
		"só_remoção": {func(m *machine) { asleep(m); wakes(m, "fica.test", "outra.test", "sai.test") },
			nil, []string{"sai.test"}, []string{"fica.test", "outra.test"}, []string{"lê", "espera e lê", "pede"}},
		"já_estava_certo": {func(m *machine) { asleep(m); wakes(m, "fica.test", "outra.test", "sai.test") },
			[]string{"fica.test"}, nil, []string{"fica.test", "outra.test", "sai.test"}, []string{"lê", "espera e lê"}},
		"sumiu": {func(m *machine) { asleep(m); wakes(m, "sai.test") },
			[]string{"fica.test"}, nil, []string{"fica.test", "sai.test"}, []string{"lê", "espera e lê", "pede"}},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t).ready(nil, "fica.test", "sai.test")
			c.change(m)
			checkErr(t, m.process().EditHosts(ctx, c.add, c.remove))
			m.hosts(name, c.want, c.want)
			m.want(name, c.ran...)
		})
	}
}

// O que a espera deixou ilegível é erro, e nenhum pedido sai sem os nomes de lá.
func TestIlegivelDepoisDaEspera(t *testing.T) {
	m := newMachine(t).ready(nil, "fica.test")
	m.status = status(beatOld, "x", 0, "")
	m.onPause = func() { m.status, m.locked = status(beatNow, "x", 0, ""), true }
	err := m.process().EditHosts(context.Background(), []string{"a.test"}, nil)
	if err == nil || isAction(err) || !strings.Contains(err.Error(), "não deixou ler o arquivo hosts") {
		t.Errorf("%v", err)
	}
	m.want("ilegível", "lê", "espera e lê")
}

// O localhost e o nome da máquina, de fora do bloco, não vão no pedido: a tarefa
// recusaria o pedido inteiro.
func TestSoOsNomesDoBloco(t *testing.T) {
	m := newMachine(t).ready(nil)
	checkErr(t, m.process().EditHosts(context.Background(), []string{"a.test"}, nil))
	if len(m.asked) != 1 || !strings.HasSuffix(m.asked[0], "\na.test\n") || strings.Count(m.asked[0], "\n") != 2 {
		t.Errorf("pedido %q", m.asked)
	}
	m.hosts("bloco", []string{"a.test"}, []string{"a.test"})
	// O fake recusa como o sync.ps1: sem isso, este teste não provaria nada.
	m.sync5s("devstack-1 x\na.test\nlocalhost\n", `"id":"x","code":`)
	if !strings.Contains(m.status, `"code":1`) || !slices.Equal(m.names, []string{"a.test"}) {
		t.Errorf("a tarefa de mentira aceitou o localhost: %s %q", m.status, m.names)
	}
}

// A resposta só vale com o id deste pedido.
func TestRespostaDoPedido(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		answer func(id string) string
		want   string
	}{
		"de_outro":       {func(string) string { return status(beatNow, "outro", 0, "") }, "não respondeu em 30 s"},
		"recusou_outro":  {func(string) string { return status(beatNow, "outro", 1, "velho") }, "não respondeu em 30 s"},
		"nenhuma":        {func(string) string { return "" }, "não respondeu em 30 s"},
		"nenhum_pedido":  {func(string) string { return status(beatNow, "", 0, "") }, "não respondeu em 30 s"},
		"erro_antes":     {func(string) string { return status(beatNow, "", 2, "hosts cortado") }, "o erro dela é: hosts cortado"},
		"recusado":       {func(id string) string { return status(beatNow, id, 1, "mais de 200 nomes") }, "não aplicou o pedido: mais de 200 nomes"},
		"windows_negou":  {func(id string) string { return status(beatNow, id, 2, "hosts preso") }, "não aplicou o pedido: hosts preso"},
		"torta":          {func(id string) string { return `{"id":"` + id + `","code":0}` }, "não se entende"},
		"quase_o_mesmo":  {func(id string) string { return status(beatNow, id+"0", 0, "") }, "não respondeu em 30 s"},
		"aplicado_tarde": {func(id string) string { return status(beatOld, id, 0, "") }, ""},
	} {
		m := newMachine(t).ready(nil)
		m.onAsk = c.answer
		err := m.process().EditHosts(ctx, []string{"a.test"}, nil)
		if c.want == "" {
			checkErr(t, err)
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "velho") ||
			isAction(err) || !strings.Contains(err.Error(), "devstack install") {
			t.Errorf("%s: %v", name, err)
		}
		m.hosts(name, []string{"a.test"}, nil)
	}
}

// Sem interop, o Linux fica pronto, nada chama o Windows e o erro diz o que falta.
func TestEscritaSemInterop(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	m := newMachine(t)
	checkErr(t, m.disk.Remove(binfmtFile))
	p := m.process()
	for what, err := range map[string]error{"confiar na CA": p.TrustCA(ctx, ca), "mudar os nomes": p.EditHosts(ctx, []string{"a.test"}, nil)} {
		if err == nil || !strings.Contains(err.Error(), "no Windows falta "+what) || !strings.Contains(err.Error(), "interop") ||
			!strings.Contains(err.Error(), "devstack install") {
			t.Errorf("%s: %v", what, err)
		}
	}
	m.want("sem interop")
	m.hosts("sem interop", []string{"a.test"}, nil)
	if yes, err := m.linux.CATrusted(ctx, ca); err != nil || !yes {
		t.Errorf("Linux: %v %v", yes, err)
	}
	if err := p.UntrustCA(ctx, ca); err == nil || !strings.Contains(err.Error(), "tirar a CA") {
		t.Errorf("UntrustCA: %v", err)
	}
}

// O erro do linux para antes de o Windows mudar.
func TestLinuxPrimeiro(t *testing.T) {
	ctx, broken := context.Background(), errors.New("quebrou")
	ca, _ := testCA(t)
	for method, do := range map[string]func(p host.Platform) error{
		"TrustCA":   func(p host.Platform) error { return p.TrustCA(ctx, ca) },
		"UntrustCA": func(p host.Platform) error { return p.UntrustCA(ctx, ca) },
		"EditHosts": func(p host.Platform) error { return p.EditHosts(ctx, []string{"a.test"}, nil) },
		"Hosts":     func(p host.Platform) error { return p.EditHosts(ctx, []string{"a.test"}, nil) },
	} {
		m := newMachine(t)
		m.linux.Fail(method, broken)
		if err := do(m.process()); !errors.Is(err, broken) || len(m.grants)+len(m.asked) != 0 {
			t.Errorf("%s: %v, chamadas %q", method, err, m.ran)
		}
	}
	m := newMachine(t)
	key := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("x")})
	for _, err := range []error{m.process().TrustCA(ctx, key), m.process().UntrustCA(ctx, key)} {
		if err == nil {
			t.Error("aceitou uma chave")
		}
	}
	if der, err := certificate(append(key, ca...)); err == nil || der != nil {
		t.Error("a chave iria para o registro da pessoa")
	}
	m.want("chave")
}

// A CA sai dos dois lados; a que não é do devstack, ou já não está lá, não pede
// administrador.
func TestUntrustCA(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	other, _ := testCA(t)
	der := derOf(t, ca)
	m := newMachine(t).ready(der)
	checkErr(t, m.linux.TrustCA(ctx, ca))
	checkErr(t, m.process().UntrustCA(ctx, ca))
	m.want("nossa", "lê", "administrador untrust")
	if yes, err := m.linux.CATrusted(ctx, ca); err != nil || yes || len(m.roots) != 0 {
		t.Errorf("ficou: linux %v %v, windows %q", yes, err, m.roots)
	}
	checkErr(t, m.process().UntrustCA(ctx, ca))
	m.want("já saiu", "lê")
	m.ready(derOf(t, other))
	m.roots = append(m.roots, strings.ToUpper(digest(der)))
	checkErr(t, m.process().UntrustCA(ctx, ca))
	m.want("posta por outro", "lê")
	m = newMachine(t).ready(der)
	m.roots = nil
	checkErr(t, m.process().UntrustCA(ctx, ca))
	m.want("tirada à mão", "lê")
	m = newMachine(t).ready(der)
	m.onGrant = func(g grant) (int, error) { m.setup = "EXIT=0 " + g.id; return 0, nil }
	if err := m.process().UntrustCA(ctx, ca); err == nil || !strings.Contains(err.Error(), "continua lá") {
		t.Errorf("não saiu: %v", err)
	}
}
