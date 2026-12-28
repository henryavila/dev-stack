package wsl

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	sid      = "S-1-5-21-1-2-3-1001"
	beatNow  = "2026-12-28T12:00:00Z"
	beatOld  = "2026-12-28T10:00:00Z"
	withTerm = "4242 (dev stack) x) S 1 4242 4242 34816 4242 0 0\n"
	noTerm   = "4242 (dev stack) x) S 1 4242 4242 0 -1 0 0\n"
)

// grant é um pedido de administrador, como a linha elevada o traz.
type grant struct{ sid, setup, mode, id, sync, ca string }

// machine é o Windows de mentira por trás do powershell.exe: faz o que os
// scripts do ADR 0029 dizem, com a entrada e a linha de verdade.
type machine struct {
	*windowsBox
	person map[string]string // HKEY_USERS\<SID>\Software\devstack
	ran    []string          // cada chamada, em ordem
	grants []grant
	asked  []string // os pedidos de nomes

	sync, status, setup, ours string // HKLM\Software\devstack
	roots                     []string
	names                     []string // o bloco do hosts

	onGrant func(g grant) (code int, err error) // no lugar da elevação; nil é aceitar
	onAsk   func(id string) string              // o status depois do pedido; nil é aplicar
	onPause func()
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	m := &machine{windowsBox: newBox(t), person: map[string]string{}}
	m.write(statFile, withTerm)
	return m
}

// ready é o Windows depois de um install inteiro.
func (m *machine) ready(ca []byte, names ...string) *machine {
	m.sync, m.status, m.names = digest([]byte(syncScript)), status(beatNow, "velho", 0, ""), names
	if ca != nil {
		m.trust(ca)
	}
	return m
}

func (m *machine) trust(der []byte) {
	m.roots = append(m.roots, strings.ToUpper(digest(der)))
	m.ours = fmt.Sprintf("%X", sha1.Sum(der))
}

func status(beat, id string, code int, reason string) string {
	return fmt.Sprintf(`{"heartbeat":"%s","id":"%s","code":%d,"error":"%s"}`, beat, id, code, reason)
}

// process é um devstack novo sobre a mesma máquina.
func (m *machine) process() host.Platform {
	return New(m.linux, host.Ports{FS: m.disk, Exec: m, Data: `/home/jo'ão"; $(x)`, Home: `/home/jo'ão"; $(x)`})
}

func (m *machine) Run(ctx context.Context, c host.Call) (host.Result, error) {
	m.t.Helper()
	if err := ctx.Err(); err != nil {
		return host.Result{}, err
	}
	if c.Root || c.Limit <= 0 || c.Dir != "/mnt/c" || len(c.Env) != 0 {
		m.t.Errorf("chamada estranha: %v %v %q %q", c.Root, c.Limit, c.Dir, c.Env)
	}
	if n := len(strings.Join(c.Argv, " ")); n > 32000 {
		m.t.Errorf("a linha tem %d caracteres", n)
	}
	code := 0
	switch c.Argv[len(c.Argv)-1] {
	case encodeCommand(lookScript):
		m.ran = append(m.ran, "lê")
	case encodeCommand(pauseScript + lookScript):
		m.ran = append(m.ran, "espera e lê")
		if m.onPause != nil {
			m.onPause()
		}
	case encodeCommand(writeScript + lookScript):
		var err error
		if code, err = m.wrote(c.Stdin); err != nil {
			return host.Result{}, err
		}
	default:
		m.t.Errorf("script desconhecido")
	}
	m.answer(map[string]any{"sync": m.sync, "status": m.status, "setup": m.setup, "ca": m.ours,
		"roots": strings.Join(m.roots, " "), "hosts": block(m.names...)})
	m.res.Code = code
	return m.res, nil
}

func (m *machine) Observe(ctx context.Context, c host.Call) (host.Result, error) {
	return m.Run(ctx, c)
}

// wrote é o write.ps1.
func (m *machine) wrote(stdin []byte) (int, error) {
	data := map[string]string{}
	for line := range strings.Lines(string(stdin)) {
		name, text, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		value, err := base64.StdEncoding.DecodeString(text)
		checkErr(m.t, err)
		data[name] = string(value)
	}
	if data["sid"] != sid {
		m.t.Errorf("SID %q", data["sid"])
	}
	for _, name := range []string{"setup", "sync", "ca", "request"} {
		if value, ok := data[name]; ok {
			m.person[name] = value
		}
	}
	code := 0
	line, elevates := data["line"]
	text, asks := data["request"]
	switch {
	case elevates:
		g := m.parse(line)
		m.ran, m.grants = append(m.ran, "administrador "+g.mode), append(m.grants, g)
		do := m.accept
		if m.onGrant != nil {
			do = m.onGrant
		}
		var err error
		if code, err = do(g); err != nil {
			return 0, err // o processo morreu: o registro fica como estava
		}
	case asks:
		m.ran, m.asked = append(m.ran, "pede"), append(m.asked, text)
		m.sync5s(text, data["want"])
	default:
		m.ran = append(m.ran, "limpa")
	}
	for _, name := range []string{"setup", "sync", "ca"} {
		delete(m.person, name)
	}
	return code, nil
}

func (m *machine) parse(line string) grant {
	form := `\A-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "` + regexp.QuoteMeta(elevateScript) +
		strings.Repeat(` '([^']*)'`, 6) + `"\z`
	f := regexp.MustCompile(form).FindStringSubmatch(line)
	if f == nil {
		m.t.Fatalf("linha elevada fora da forma: %q", line)
	}
	return grant{f[1], f[2], f[3], f[4], f[5], f[6]}
}

// accept é a pessoa aceitando, e o elevate.ps1 e o setup.ps1 rodando.
func (m *machine) accept(g grant) (int, error) {
	if g.sid != sid || digest([]byte(m.person["setup"])) != g.setup || m.person["setup"] != setupScript {
		m.t.Errorf("o elevate.ps1 recusaria: %+v", g)
	}
	switch g.mode {
	case "install":
		if digest([]byte(m.person["sync"])) != g.sync {
			m.t.Error("o setup.ps1 recusaria o sync")
		}
		if g.ca != "" {
			if digest([]byte(m.person["ca"])) != g.ca {
				m.t.Error("o setup.ps1 recusaria a CA")
			}
			m.trust([]byte(m.person["ca"]))
		}
		m.sync, m.status = g.sync, status(beatNow, "", 0, "")
	case "untrust":
		m.roots, m.ours = nil, ""
	default:
		m.t.Errorf("modo %q", g.mode)
	}
	m.setup = "feito\nEXIT=0 " + g.id
	return 0, nil
}

// sync5s é uma volta da tarefa sobre o pedido.
func (m *machine) sync5s(text, want string) {
	first, rest, _ := strings.Cut(text, "\n")
	id, ok := strings.CutPrefix(first, "devstack-1 ")
	if !ok || want != `"id":"`+id+`","code":` || (rest != "" && !strings.HasSuffix(rest, "\n")) {
		m.t.Errorf("pedido %q, espera por %q", text, want)
	}
	if m.onAsk != nil {
		m.status = m.onAsk(id)
		return
	}
	m.names, m.status = strings.Fields(rest), status(beatNow, id, 0, "")
}

// want confere as chamadas desde a última vez, e que nada do que a elevação lê
// ficou no registro da pessoa.
func (m *machine) want(what string, ran ...string) {
	m.t.Helper()
	if !slices.Equal(m.ran, ran) {
		m.t.Errorf("%s: chamadas %q, quer %q", what, m.ran, ran)
	}
	m.ran = nil
	if left := slices.Sorted(maps.Keys(m.person)); len(left) > 1 || (len(left) == 1 && left[0] != "request") {
		m.t.Errorf("%s: ficou no registro da pessoa: %q", what, left)
	}
}

func (m *machine) hosts(what string, linux, windows []string) {
	m.t.Helper()
	got, err := m.linux.Hosts(context.Background())
	checkErr(m.t, err)
	if !slices.Equal(got, linux) || !slices.Equal(m.names, windows) {
		m.t.Errorf("%s: linux %q, windows %q; quer %q e %q", what, got, m.names, linux, windows)
	}
}
