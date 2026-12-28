package testkit

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// defect é um provider com um defeito e a falha que o harness tem de dar.
type defect struct {
	name string
	m    mock
	want string
}

func runDefects(t *testing.T, all []defect) {
	t.Helper()
	for _, d := range all {
		t.Run(d.name, func(t *testing.T) {
			if rec := d.m.run(t); !rec.failed(d.want) {
				t.Errorf("falhas = %q, sem %q", rec.msgs, d.want)
			}
		})
	}
}

// with troca o Apply de um efeito.
func (m mock) with(e domain.Effect, fn applyFunc) mock {
	m.apply = maps.Clone(m.apply)
	m.apply[e] = fn
	return m
}

// also roda extra depois do Apply certo.
func (m mock) also(e domain.Effect, extra applyFunc) mock {
	right := m.apply[e]
	return m.with(e, func(ctx context.Context, rw host.Ports) error {
		if err := right(ctx, rw); err != nil {
			return err
		}
		return extra(ctx, rw)
	})
}

// edit muda o Case.
func (m mock) edit(fn func(c *Case)) mock {
	fn(&m.Case)
	return m
}

func nothing(context.Context, host.Ports) error { return nil }

// TestContratoRemocao cobre a remoção que deixa algo para trás. Só o service
// pode continuar existindo depois dela.
func TestContratoRemocao(t *testing.T) {
	const back = "remoção não voltou o fake"
	still := serviceMock("redis")
	still.Describe = describe(domain.KindFile, domain.RemovalTested)
	still.Sample.Kind = domain.KindFile
	runDefects(t, []defect{
		{"outro tipo ainda existe", still, "Observe depois da remoção ainda diz Exists"},
		{"serviço de pé", serviceMock("redis").with(domain.EffectDestructive, nothing), back},
		{"CA confiada", caMock().with(domain.EffectDestructive, func(_ context.Context, rw host.Ports) error {
			return removeCAFiles(rw)
		}), back},
		{"nome no hosts", siteMock().with(domain.EffectDestructive, func(ctx context.Context, rw host.Ports) error {
			return rw.Platform.RemoveSite(ctx, siteID)
		}), back},
		{"instala outro pacote", siteMock().also(domain.EffectDestructive, packageMock().apply[domain.EffectCreate]), back},
		{"apaga o que o Prepare pôs", siteMock().also(domain.EffectDestructive, func(_ context.Context, rw host.Ports) error {
			return removeCAFiles(rw)
		}), "remoção mexeu no que o Prepare pôs: arquivo"},
	})
}

func TestContratoPrepare(t *testing.T) {
	runDefects(t, []defect{
		{"falha", siteMock().edit(func(c *Case) {
			c.Prepare = func(context.Context, host.Ports) error { return errors.New("quebrou") }
		}), "Prepare falhou: quebrou"},
		{"não conta como create", siteMock().with(domain.EffectCreate, nothing), "create não mudou o fake"},
		{"estraga o vizinho", siteMock().edit(func(c *Case) { c.Prepare = wreckHosts }), "Prepare mexeu no que é de outro"},
	})
	read, blind := packageMock(), packageMock()
	blind.observe = func(context.Context, host.ReadPorts) (domain.State, error) { return domain.State{}, nil }
	runDefects(t, []defect{{"não vê o que criou", blind, "Observe depois do create não diz Exists"}})
	runDefects(t, []defect{{"read instala", read.with(domain.EffectRead, read.apply[domain.EffectCreate]), "ação read mudou o fake"}})
}

// wreckHosts tira todos os nomes do bloco, também os dos outros.
func wreckHosts(ctx context.Context, rw host.Ports) error {
	names, err := rw.Platform.Hosts(ctx)
	if err != nil {
		return err
	}
	return rw.Platform.EditHosts(ctx, nil, names)
}

// inside dá acesso ao fake por baixo da porta: não há método que tire um
// pacote, nem que liste os sites.
func inside(fn func(s platformState)) applyFunc {
	return func(_ context.Context, rw host.Ports) error {
		p := rw.Platform.(*Platform)
		p.mu.Lock()
		defer p.mu.Unlock()
		fn(p.state)
		return nil
	}
}

// TestContratoVizinhos prova que create, reparo e remoção que mexem em
// qualquer coisa de outro projeto reprovam, e dizem em quê.
func TestContratoVizinhos(t *testing.T) {
	wrecks := map[string]applyFunc{
		"hosts": wreckHosts,
		"site": inside(func(s platformState) {
			maps.DeleteFunc(s.sites, func(id string, _ host.SiteFiles) bool { return id != siteID })
		}),
		"site trocado": inside(func(s platformState) {
			for id := range s.sites {
				s.sites[id] = host.SiteFiles{Conf: []byte("x")}
			}
		}),
		"serviço":           func(ctx context.Context, rw host.Ports) error { return rw.Platform.RemoveService(ctx, "nginx") },
		"pacote":            inside(func(s platformState) { delete(s.packages, "vizinho") }),
		"pacote do serviço": inside(func(s platformState) { delete(s.packages, "nginx") }),
		"arquivo": func(_ context.Context, rw host.Ports) error {
			entries, err := rw.FS.ReadDir(rw.Home)
			if err != nil {
				return err
			}
			for _, e := range entries {
				if !e.IsDir() {
					err = errors.Join(err, rw.FS.Remove(rw.Home+"/"+e.Name()))
				}
			}
			return err
		},
	}
	var all []defect
	for what, wreck := range wrecks {
		what, _, _ := strings.Cut(what, " ")
		for phase, effect := range map[string]domain.Effect{
			"create": domain.EffectCreate, "reparo rewrite": domain.EffectRewrite, "remoção": domain.EffectDestructive,
		} {
			all = append(all, defect{phase + " " + what, siteMock().also(effect, wreck), phase + " mexeu no que é de outro projeto: " + what})
		}
	}
	runDefects(t, all)
	stop := func(ctx context.Context, rw host.Ports) error { return rw.Platform.RemoveService(ctx, "redis") }
	runDefects(t, []defect{
		{"o exemplo é o nginx", serviceMock("nginx").also(domain.EffectCreate, stop), "create mexeu no que é de outro projeto: serviço"},
		{"o Break mexe", siteMock().edit(func(c *Case) { c.Repairs[0].Break = wreckHosts }), "Break mexeu no que é de outro projeto: hosts"},
	})
}

// TestVizinhosNomeProprio prova que o nome do vizinho nunca é o do exemplo.
func TestVizinhosNomeProprio(t *testing.T) {
	for _, r := range []domain.Resource{
		{Kind: domain.KindSite, ID: "vizinho.test"},
		{Kind: domain.KindSite, ID: siteID, Spec: map[string]string{"aliases": "a.test vizinho.test"}},
		{Kind: domain.KindPackage, ID: "vizinho"},
		{Kind: domain.KindPackage, ID: "nginx"},
		{Kind: domain.KindService, ID: "nginx"},
	} {
		w, err := newWorld(r)
		must(t, err)
		st := w.platform.snapshot()
		if _, ok := st.packages[r.ID]; ok || st.running[r.ID] {
			t.Errorf("%s: o exemplo já está no host", r.Ref())
		}
		if len(st.hosts) != 1 || len(st.sites) != 1 || len(st.running) != 1 || len(st.packages) != 2 {
			t.Errorf("%s: vizinhos = %+v", r.Ref(), st)
		}
		if st.hosts["vizinho.test"] && r.Kind == domain.KindSite {
			t.Errorf("%s: o vizinho tem o nome do exemplo", r.Ref())
		}
	}
}

func TestContratoReparos(t *testing.T) {
	repair := func(m mock, fn func(r *Repair)) mock { return m.edit(func(c *Case) { fn(&c.Repairs[0]) }) }
	boom := func(context.Context, host.Ports) error { return errors.New("quebrou") }
	runDefects(t, []defect{
		{"service sem start", serviceMock("redis").edit(func(c *Case) { c.Repairs = nil }), "falta o reparo start"},
		{"site só com start", repair(siteMock().edit(func(c *Case) { c.Repairs = c.Repairs[:1] }),
			func(r *Repair) { r.Effect = domain.EffectStart }), "falta o reparo rewrite"},
		{"start não sobe", serviceMock("redis").with(domain.EffectStart, nothing), "reparo start não consertou"},
		{"rewrite não reescreve", siteMock().with(domain.EffectRewrite, nothing), "reparo rewrite não consertou"},
		{"start sem suporte", serviceMock("redis").with(domain.EffectStart, nil), "reparo start falhou"},
		{"Break não estraga", repair(siteMock(), func(r *Repair) { r.Break = nothing }), "Check passou depois do Break"},
		{"Break falha", repair(siteMock(), func(r *Repair) { r.Break = boom }), "Break falhou: quebrou"},
		{"efeito create", repair(toolMock(), func(r *Repair) { r.Effect = domain.EffectCreate }), "reparo com efeito"},
		{"sem Check", repair(toolMock(), func(r *Repair) { r.Check = nil }), "reparo sem Break ou sem Check"},
		{"sem Break", repair(toolMock(), func(r *Repair) { r.Break = nil }), "reparo sem Break ou sem Check"},
	})
}

// swallow roda fn com a Platform trocada por uma que esconde o erro.
func swallow(fn applyFunc, hide func(p host.Platform) host.Platform) applyFunc {
	return func(ctx context.Context, rw host.Ports) error {
		rw.Platform = hide(rw.Platform)
		return fn(ctx, rw)
	}
}

type quietHosts struct{ host.Platform }

func (q quietHosts) EditHosts(ctx context.Context, add, remove []string) error {
	_ = q.Platform.EditHosts(ctx, add, remove)
	return nil
}

// quietSecond só devolve o erro da primeira pasta.
type quietSecond struct {
	host.Platform
	seen *int
}

func (q quietSecond) AllowTraverse(ctx context.Context, dir string) error {
	*q.seen++
	if err := q.Platform.AllowTraverse(ctx, dir); *q.seen == 1 {
		return err
	}
	return nil
}

// staleRedis é o redis num host com as listas vazias, criado por create.
func staleRedis(refresh applyFunc) mock {
	m := serviceMock("redis")
	right := m.apply[domain.EffectCreate]
	m = m.with(domain.EffectCreate, func(ctx context.Context, rw host.Ports) error {
		if err := refresh(ctx, rw); err != nil {
			return err
		}
		return right(ctx, rw)
	})
	return m.edit(func(c *Case) {
		c.Prepare = func(_ context.Context, rw host.Ports) error {
			rw.Platform.(*Platform).StaleLists()
			return nil
		}
	})
}

// TestContratoListas prova que o harness aceita o provider que atualiza as
// listas, com remoção e reparo, e acusa o que não atualiza, o que engole o erro
// e a ação read que atualiza.
func TestContratoListas(t *testing.T) {
	refresh := func(ctx context.Context, rw host.Ports) error { return rw.Platform.RefreshPackages(ctx) }
	if rec := staleRedis(refresh).run(t); len(rec.msgs) != 0 {
		t.Errorf("provider certo reprovado: %q", rec.msgs)
	}
	runDefects(t, []defect{
		{"não atualiza", staleRedis(nothing), "create falhou"},
		{"engole o erro", staleRedis(func(ctx context.Context, rw host.Ports) error {
			_ = refresh(ctx, rw)
			return nil
		}), "create engoliu o erro de RefreshPackages"},
		{"read atualiza", staleRedis(refresh).with(domain.EffectRead, refresh), "ação read mudou o fake"},
	})
}

// TestContratoErroEngolido prova que o erro de cada chamada tem de voltar, em
// cada fase.
func TestContratoErroEngolido(t *testing.T) {
	quiet := func(p host.Platform) host.Platform { return quietHosts{p} }
	second := func(p host.Platform) host.Platform { return quietSecond{p, new(int)} }
	hide := func(m mock, e domain.Effect, h func(host.Platform) host.Platform) mock {
		return m.with(e, swallow(m.apply[e], h))
	}
	absent := caMock()
	absent.observe = func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
		st, err := caMock().observe(ctx, ro)
		if err != nil {
			return domain.State{}, nil
		}
		return st, nil
	}
	start := serviceMock("redis")
	noScript := toolMock()
	noScript.observe = func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
		st, _ := toolMock().observe(ctx, ro)
		return st, nil
	}
	runDefects(t, []defect{
		{"create", hide(siteMock(), domain.EffectCreate, quiet), "create engoliu o erro de EditHosts"},
		{"reparo", hide(siteMock(), domain.EffectRewrite, quiet), "reparo rewrite engoliu o erro de EditHosts"},
		{"remoção", hide(siteMock(), domain.EffectDestructive, quiet), "remoção engoliu o erro de EditHosts"},
		{"observe", absent, "Observe depois do create engoliu o erro de CATrusted"},
		{"segundo uso", hide(siteMock(), domain.EffectCreate, second), "create engoliu o erro de AllowTraverse"},
		{"start", start.with(domain.EffectStart, func(ctx context.Context, rw host.Ports) error {
			_ = rw.Platform.StartService(ctx, "redis")
			return nil
		}), "reparo start engoliu o erro de StartService"},
		{"troca o erro", start.with(domain.EffectCreate, func(ctx context.Context, rw host.Ports) error {
			if rw.Platform.InstallService(ctx, "redis") != nil {
				return errors.New("não deu")
			}
			return nil
		}), "create engoliu o erro de InstallService"},
		{"comando do create", toolMock().with(domain.EffectCreate, func(ctx context.Context, rw host.Ports) error {
			_, _ = rw.Exec.Run(ctx, curlCall())
			return errors.Join(putFile(rw.FS, rw.Data+"/bin/mise", []byte("x")), installNode(ctx, rw))
		}), "create engoliu o erro do comando 1: curl"},
		{"comando do observe", noScript, "Observe depois do create engoliu o erro do comando 1: mise"},
	})
}

func TestContratoRoteiro(t *testing.T) {
	extra := Step{Call: miseCall("prune")}
	stray := func(ctx context.Context, rw host.Ports) error {
		_, _ = rw.Exec.Run(ctx, miseCall("prune"))
		return nil
	}
	undeclared := toolMock()
	undeclared.observe = func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
		_, _ = ro.Exec.Observe(ctx, curlCall())
		return toolMock().observe(ctx, ro)
	}
	script := func(m mock, fn func(c *Case)) mock { return m.edit(fn) }
	runDefects(t, []defect{
		{"sobra no create", script(toolMock(), func(c *Case) { c.Script.Create = append(c.Script.Create, extra) }), "create deixou passo no roteiro"},
		{"sobra no observe", script(toolMock(), func(c *Case) { c.Script.Absent = []Step{extra} }), "Observe deixou passo no roteiro"},
		{"sobra depois do create", script(toolMock(), func(c *Case) { c.Script.Present = append(c.Script.Present, extra) }), "Observe depois do create deixou passo no roteiro"},
		{"sobra na remoção", script(caMock(), func(c *Case) { c.Script.Remove = []Step{extra} }), "remoção deixou passo no roteiro"},
		{"sobra no reparo", script(toolMock(), func(c *Case) { c.Repairs[0].Script = append(c.Repairs[0].Script, extra) }), "reparo rewrite deixou passo no roteiro"},
		{"sem roteiro", script(toolMock(), func(c *Case) { c.Script = Script{} }), "create falhou: testkit: chamada fora do roteiro"},
		{"fora do roteiro e engolido", toolMock().also(domain.EffectCreate, stray), "create rodou comando recusado: mise prune"},
		{"não declarado e engolido", undeclared, "Observe rodou comando recusado: curl"},
	})
}

// TestPlatformCandidata prova que a candidata é a do repositório do fake, e
// vazia quando ele não tem o pacote.
func TestPlatformCandidata(t *testing.T) {
	ctx, p := context.Background(), NewPlatform(domain.PlatformLinux)
	for _, want := range []string{"", "9.9.9"} {
		p.candidates["redis"] = want
		if got := service(t, p, "redis"); got != (host.ServiceState{Candidate: want}) {
			t.Errorf("Service = %+v, quer só a candidata %q", got, want)
		}
	}
	must(t, p.InstallService(ctx, "redis"))
	if got := service(t, p, "redis"); got.Version != "9.9.9" || got.Candidate != "" {
		t.Errorf("instalado = %+v, quer a versão 9.9.9", got)
	}
}
