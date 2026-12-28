package wsl

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	statFile = "/proc/self/stat"

	// Os códigos do write.ps1 que esperam pela pessoa.
	codeRefused exitCode = 3
	codeSlow    exitCode = 4

	requestLimit = 90 * time.Second                    // 30 s pela tarefa, e o PowerShell frio
	elevateLimit = 6 * time.Minute                     // 5 min pela pessoa, 30 s pela tarefa
	pauseScript  = "[Threading.Thread]::Sleep(7000)\n" // mais que uma volta da tarefa
	elevatedArgs = "-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "

	modeInstall = "install"
	modeUntrust = "untrust"
)

// waiting é o que só anda quando a pessoa aceita o pedido de administrador do
// Windows: não é falha do devstack.
// escolha do executor: vale como host.ErrNoRoot, o único erro que o app leva ao
// estado action.
type waiting struct{ why string }

func (w waiting) Error() string { return w.why }

func (w waiting) Is(target error) bool { return target == host.ErrNoRoot }

// lack é o que falta no Windows e só um administrador põe.
type lack struct {
	beat bool // a tarefa não existe, parou, ou o status dela não se entende
	sync bool // o script aprovado é outro, ou nenhum
	ca   bool
}

// lacks decide sem fazer nada. Sem o certificado, a CA não é olhada. O que o
// Windows não deixou ler é erro, nunca falta.
func (w windows) lacks(der []byte) (lack, error) {
	if w.Sync == nil || w.Status == nil {
		return lack{}, errors.New("o Windows não deixou ler o que o devstack instalou nele")
	}
	t, err := w.task()
	l := lack{beat: err != nil || !t.alive, sync: *w.Sync != digest([]byte(syncScript))}
	if der == nil {
		return l, nil
	}
	trusted, err := w.trusts(der)
	l.ca = !trusted
	return l, err
}

// prepare deixa o Windows com a tarefa viva, o script desta versão e, se veio, a
// CA. Só eleva se algo falta, e leva tudo o que falta de uma vez.
func (p *platform) prepare(ctx context.Context, win windows, der []byte) (windows, error) {
	need, err := win.lacks(der)
	// A máquina que acabou de acordar tem o heartbeat de antes de dormir.
	if err == nil && need == (lack{beat: true}) && *win.Status != "" {
		if win, err = p.read.talk(ctx, pauseScript+lookScript, nil, lookLimit); err == nil {
			need, err = win.lacks(der)
		}
	}
	if err != nil {
		return windows{}, err
	}
	if need == (lack{}) {
		return win, nil
	}
	if !need.ca {
		der = nil // vazia, a elevação não mexe na CA
	}
	if win, err = p.elevate(ctx, win, modeInstall, der); err != nil {
		return windows{}, err
	}
	if need, err = win.lacks(der); err == nil && need != (lack{}) {
		err = errors.New("o comando elevado terminou bem, e o Windows não ficou como o pedido")
	}
	return win, err
}

// elevate faz o pedido de administrador e confere o resultado, que só vale com o
// id deste pedido.
func (p *platform) elevate(ctx context.Context, win windows, mode string, der []byte) (windows, error) {
	if p.asked {
		return windows{}, waiting{"o devstack só pede administrador uma vez por comando, e já pediu"}
	}
	if !p.terminal() {
		return windows{}, waiting{"falta um pedido de administrador, e o devstack só o faz a partir de um terminal"}
	}
	id := newID()
	line, err := elevatedLine(*win.SID, mode, id, der)
	if err != nil {
		return windows{}, err
	}
	fields := map[string]string{"sid": *win.SID, "line": line, "setup": setupScript}
	if mode == modeInstall {
		fields["sync"] = syncScript
	}
	if der != nil {
		fields["ca"] = string(der)
	}
	p.asked = true
	got, err := p.read.talk(ctx, writeScript+lookScript, input(fields), elevateLimit)
	switch {
	case err == nil:
		return got, got.result(id)
	case errors.Is(err, codeRefused):
		return windows{}, waiting{"o pedido de administrador do Windows foi recusado"}
	case !errors.Is(err, codeSlow):
		// O write.ps1 pode ter morrido no meio: o que ele deixou no registro sai agora.
		_, _ = p.read.talk(context.WithoutCancel(ctx), writeScript+lookScript,
			input(map[string]string{"sid": *win.SID}), lookLimit)
	}
	if errors.Is(err, codeSlow) || errors.Is(err, host.ErrLimit) {
		err = waiting{"o pedido de administrador do Windows não terminou em 5 minutos"}
	}
	return windows{}, err
}

// terminal diz se o processo tem um: o quinto campo depois do nome, que pode ter
// espaço e parêntese, é o número dele. O stdout não serve: ele pode ir a um pipe.
func (p *platform) terminal() bool {
	text, err := p.read.files.ReadFile(statFile)
	if err != nil {
		return false
	}
	f := strings.Fields(string(text[strings.LastIndex(string(text), ")")+1:]))
	return len(f) > 4 && f[4] != "0"
}

// elevatedLine são os argumentos do PowerShell elevado: o elevate.ps1 e seis
// valores. Cada um só entra numa forma que não tem aspas, cifrão nem espaço.
func elevatedLine(sid, mode, id string, der []byte) (string, error) {
	ca := ""
	if der != nil {
		ca = digest(der)
	}
	values := " '" + strings.Join([]string{sid, digest([]byte(setupScript)), mode, id, digest([]byte(syncScript)), ca}, "' '") + "'"
	const hash = `[0-9a-f]{64}`
	form := `\A 'S-1-[0-9-]{1,60}' '` + hash + `' '(` + modeInstall + `|` + modeUntrust + `)' '[a-z0-9-]{1,64}' '` +
		hash + `' '(` + hash + `)?'\z`
	if !regexp.MustCompile(form).MatchString(values) {
		return "", errors.New("um valor do comando elevado está fora da forma: nada foi pedido")
	}
	return elevatedArgs + `"` + elevateScript + values + `"`, nil
}

// result lê o valor setup. O código do processo elevado não chega aqui, e o
// texto é de fora: só vai para o erro limpo.
func (w windows) result(id string) error {
	if w.Setup == nil {
		return errors.New("o Windows não deixou ler o resultado do comando elevado")
	}
	text := strings.TrimSpace(*w.Setup)
	at := strings.LastIndex(text, "\n") + 1
	last := text[at:]
	switch {
	case last == "EXIT=0 "+id:
		return nil
	case strings.HasPrefix(last, "EXIT=") && strings.HasSuffix(last, " "+id):
		return fmt.Errorf("o comando elevado falhou: %s", oneLine(text[:at]))
	}
	return errors.New("o comando elevado não deixou resultado: o motivo apareceu na janela dele por 20 s; " +
		`se ele se repete, um administrador confere a pasta %ProgramFiles%\devstack e a chave HKLM\Software\devstack`)
}

// oneLine deixa um texto do Windows pronto para o erro: uma linha, sem caractere
// que mexe no terminal, e só o fim, onde o motivo está.
func oneLine(text string) string {
	text = strings.Map(func(r rune) rune {
		if unsafe(r) && r != '\n' {
			return -1
		}
		return r
	}, text)
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == '\n' }), " | ")
	if over := utf8.RuneCountInString(text) - maxReason; over > 0 {
		return "…" + string([]rune(text)[over:])
	}
	return text
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// newID é o nome de um pedido, novo a cada um.
func newID() string {
	id := make([]byte, 16)
	_, _ = rand.Read(id) // não devolve erro desde o Go 1.24
	return hex.EncodeToString(id)
}

// input é a entrada do write.ps1: um nome e o valor em base64 por linha.
func input(fields map[string]string) []byte {
	var out []byte
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		out = fmt.Appendf(out, "%s %s\n", name, base64.StdEncoding.EncodeToString([]byte(fields[name])))
	}
	return out
}
