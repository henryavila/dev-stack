package testkit

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// TestContratoCreateErrado prova que o create tem de deixar o recurso como o
// pedido, e não só existindo.
func TestContratoCreateErrado(t *testing.T) {
	blind := packageMock()
	blind.observe = func(context.Context, host.ReadPorts) (domain.State, error) { return domain.State{Exists: true}, nil }
	runDefects(t, []defect{
		{"site com outro conf", siteMock().also(domain.EffectCreate, func(ctx context.Context, rw host.Ports) error {
			return rw.Platform.WriteSite(ctx, siteID, host.SiteFiles{Conf: []byte("errado")})
		}), "o Check falhou depois do create"},
		{"serviço instalado e parado", serviceMock("redis").also(domain.EffectCreate, func(ctx context.Context, rw host.Ports) error {
			return rw.Platform.RemoveService(ctx, "redis")
		}), "o Check falhou depois do create"},
		{"existe antes do create", blind, "Observe antes do create já diz Exists"},
	})
}

// editRC troca o .bashrc pelo que fn devolve.
func editRC(fn func(text string) string) applyFunc {
	return func(_ context.Context, rw host.Ports) error {
		data, err := rw.FS.ReadFile(rw.Home + "/.bashrc")
		if err != nil {
			return err
		}
		return rw.FS.WriteFile(rw.Home+"/.bashrc", []byte(fn(string(data))), 0o644)
	}
}

// TestContratoBashrc prova que o que a pessoa tem no .bashrc continua lá, em
// ordem, com as linhas inteiras.
func TestContratoBashrc(t *testing.T) {
	overwrite := editRC(func(string) string { return miseBlock })
	// Acrescenta sem olhar se a última linha terminou.
	glue := func(ctx context.Context, rw host.Ports) error {
		for _, c := range []host.Call{curlCall(), miseCall("install", "node@22")} {
			if _, err := runOK(ctx, rw, c); err != nil {
				return err
			}
		}
		if err := putFile(rw.FS, rw.Data+"/bin/mise", nil); err != nil {
			return err
		}
		return editRC(func(s string) string { return s + miseBlock })(ctx, rw)
	}
	reversed := editRC(func(s string) string {
		lines := strings.SplitAfter(s, "\n")
		slices.Reverse(lines)
		return strings.Join(lines, "\n")
	})
	// O Prepare também pode pôr linha no .bashrc, e ela fica.
	mine := toolMock().also(domain.EffectCreate, editRC(func(s string) string {
		return strings.Replace(s, "alias preparado\n", "", 1)
	}))
	mine.Prepare = editRC(func(s string) string { return s + "\nalias preparado\n" })
	remove := func(_ context.Context, rw host.Ports) error { return rw.FS.Remove(rw.Home + "/.bashrc") }
	const rc = " mexeu no que é de outro projeto: arquivo " + worldRC
	runDefects(t, []defect{
		{"create sobrescreve", toolMock().also(domain.EffectCreate, overwrite), "create" + rc},
		{"create cola na última linha", toolMock().with(domain.EffectCreate, glue), "create" + rc},
		{"create troca a ordem", toolMock().also(domain.EffectCreate, reversed), "create" + rc},
		{"reparo sobrescreve", toolMock().also(domain.EffectRewrite, overwrite), "reparo rewrite" + rc},
		{"create tira a linha do Prepare", mine, "create mexeu no que o Prepare pôs: arquivo " + worldRC},
		{"remoção apaga", siteMock().also(domain.EffectDestructive, remove), "remoção" + rc},
	})
}

// TestContratoZshrc prova a mesma regra no .zshrc que o Prepare pôs: o bloco
// pode entrar, e as linhas de antes ficam.
func TestContratoZshrc(t *testing.T) {
	right := toolMock()
	right.Prepare = func(_ context.Context, rw host.Ports) error {
		return rw.FS.WriteFile(rw.Home+"/.zshrc", []byte("setopt autocd\nbindkey -v"), 0o644)
	}
	if rec := right.run(t); len(rec.msgs) != 0 {
		t.Errorf("falhas = %q, quer nenhuma", rec.msgs)
	}
	overwrite := func(_ context.Context, rw host.Ports) error {
		return rw.FS.WriteFile(rw.Home+"/.zshrc", []byte(miseBlock), 0o644)
	}
	const zshrc = " mexeu no que o Prepare pôs: arquivo " + worldZshRC
	runDefects(t, []defect{
		{"create sobrescreve", right.also(domain.EffectCreate, overwrite), "create" + zshrc},
		{"reparo sobrescreve", right.also(domain.EffectRewrite, overwrite), "reparo rewrite" + zshrc},
	})
}

// TestContratoRecusado prova que o comando que o Exec recusa reprova, mesmo com
// o erro engolido.
func TestContratoRecusado(t *testing.T) {
	quiet := func(c host.Call) mock {
		return toolMock().also(domain.EffectCreate, func(ctx context.Context, rw host.Ports) error {
			_, _ = rw.Exec.Run(ctx, c)
			return nil
		})
	}
	noLimit, badName := miseCall("prune"), miseCall()
	noLimit.Limit = 0
	badName.Argv = []string{"-prune"}
	unlimited := toolMock()
	unlimited.observe = func(ctx context.Context, ro host.ReadPorts) (domain.State, error) {
		_, _ = ro.Exec.Observe(ctx, noLimit)
		return toolMock().observe(ctx, ro)
	}
	check := toolMock().edit(func(c *Case) {
		c.Repairs[0].Check = func(ctx context.Context, ro host.ReadPorts) error {
			_, _ = ro.Exec.Observe(ctx, miseCall("prune"))
			return nil
		}
	})
	runDefects(t, []defect{
		{"no Check", check, "o Check rodou comando: mise prune"},
		{"sem limite", quiet(noLimit), "create rodou comando recusado: mise prune"},
		{"nome inválido", quiet(badName), "create rodou comando recusado: -prune"},
		{"sem limite no observe", unlimited, "Observe rodou comando recusado: mise prune"},
	})
}

// TestContratoCodigoDeSaida prova que o Apply tem de devolver erro quando o
// comando termina mal, e que o erro da porta tem de voltar como veio.
func TestContratoCodigoDeSaida(t *testing.T) {
	install := func(ctx context.Context, rw host.Ports) error {
		if _, err := rw.Exec.Run(ctx, miseCall("install", "node@22")); err != nil {
			return err
		}
		return addBlock(rw)
	}
	create := func(ctx context.Context, rw host.Ports) error {
		res, err := rw.Exec.Run(ctx, curlCall())
		if err != nil {
			return err
		}
		return errors.Join(putFile(rw.FS, rw.Data+"/bin/mise", res.Stdout), installNode(ctx, rw))
	}
	other := func(ctx context.Context, rw host.Ports) error {
		if _, err := runOK(ctx, rw, miseCall("install", "node@22")); err != nil {
			return errors.New("não deu")
		}
		return addBlock(rw)
	}
	runDefects(t, []defect{
		{"create", toolMock().with(domain.EffectCreate, create), "create engoliu o código de saída do comando 1: curl"},
		{"reparo", toolMock().with(domain.EffectRewrite, install), "reparo rewrite engoliu o código de saída do comando 1: mise install"},
		{"troca o erro", toolMock().with(domain.EffectRewrite, other), "reparo rewrite engoliu o erro do comando 1: mise install"},
	})
}

// TestContratoPreparo prova que o que o Prepare pôs fica igual.
func TestContratoPreparo(t *testing.T) {
	untrust := func(ctx context.Context, rw host.Ports) error {
		certPath, _ := caPaths(rw.Data)
		cert, err := rw.FS.ReadFile(certPath)
		if err != nil {
			return err
		}
		return rw.Platform.UntrustCA(ctx, cert)
	}
	open := siteMock().also(domain.EffectDestructive, inside(func(s platformState) { delete(s.open, "/srv") }))
	open.Prepare = func(ctx context.Context, rw host.Ports) error {
		return errors.Join(createCA(ctx, rw), rw.Platform.AllowTraverse(ctx, "/srv"))
	}
	const prepared = " mexeu no que o Prepare pôs: "
	runDefects(t, []defect{
		{"create troca a CA", siteMock().also(domain.EffectCreate, createCA), "create" + prepared + "arquivo"},
		{"create tira a confiança", siteMock().also(domain.EffectCreate, untrust), "create" + prepared + "ca"},
		{"reparo troca a CA", siteMock().also(domain.EffectRewrite, createCA), "reparo rewrite" + prepared + "arquivo"},
		{"reparo tira a confiança", siteMock().also(domain.EffectRewrite, untrust), "reparo rewrite" + prepared + "ca"},
		{"remoção tira a travessia", open, "remoção" + prepared + "travessia /srv"},
		{"remoção tira a confiança", siteMock().also(domain.EffectDestructive, untrust), "remoção" + prepared + "ca"},
	})
}

// TestContratoRemocaoDeclarada prova que a remoção de cada tipo é a do ADR 0028.
func TestContratoRemocaoDeclarada(t *testing.T) {
	var all []defect
	for _, m := range []mock{serviceMock("redis"), caMock(), siteMock(), packageMock(), toolMock()} {
		d := m.Describe()
		other := domain.RemovalNever
		if d.Removal == other {
			other = domain.RemovalTested
		}
		m.Describe = describe(d.Kind, other, d.Observations...)
		all = append(all, defect{string(d.Kind), m, "a remoção declarada tem de ser " + string(d.Removal)})
	}
	runDefects(t, all)
}
