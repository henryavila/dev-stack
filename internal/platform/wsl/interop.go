package wsl

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	mountsFile = "/proc/mounts"
	binfmtFile = "/proc/sys/fs/binfmt_misc/WSLInterop" // com o systemd, pode ter "-late" no fim
	shellName  = "powershell.exe"
	shellPath  = "/Windows/System32/WindowsPowerShell/v1.0/" + shellName

	lookLimit = 30 * time.Second // o PowerShell frio, com o antivírus olhando
)

// drives devolve onde estão montados os discos do Windows, o C: primeiro. No WSL
// 2 a montagem é 9p com aname=drvfs; no WSL 1, drvfs. Pasta de rede e pasta de
// dentro de um disco não contam.
func drives(mounts string) []string {
	var system, rest []string
	for line := range strings.Lines(mounts) {
		f := strings.Fields(line)
		if len(f) != 6 {
			continue
		}
		options := strings.FieldsFunc(f[3], func(r rune) bool { return r == ',' || r == ';' })
		if f[2] != "drvfs" && (f[2] != "9p" || !slices.Contains(options, "aname=drvfs")) {
			continue
		}
		letter, colon := strings.CutSuffix(strings.TrimSuffix(unescape(f[0]), `\`), ":")
		switch {
		case !colon || len(letter) != 1:
		case strings.EqualFold(letter, "C"):
			system = append(system, unescape(f[1]))
		default:
			rest = append(rest, unescape(f[1]))
		}
	}
	return append(system, rest...)
}

// unescape desfaz os quatro escapes que o kernel põe no /proc/mounts.
func unescape(field string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(field)
}

// windowsDisk acha o disco que tem o PowerShell. O erro diz por que não dá para
// falar com o Windows.
func (r *reader) windowsDisk() (string, error) {
	on := func(name string) bool {
		text, err := r.files.ReadFile(name)
		return err == nil && strings.HasPrefix(string(text), "enabled")
	}
	if !on(binfmtFile) && !on(binfmtFile+"-late") {
		return "", errors.New("o WSL está sem o interop, que roda programas do Windows: " +
			"confira o [interop] do /etc/wsl.conf")
	}
	mounts, err := r.files.ReadFile(mountsFile)
	if err != nil {
		return "", fmt.Errorf("procurar o disco do Windows: %w", err)
	}
	for _, disk := range drives(string(mounts)) {
		if _, err := r.files.Stat(disk + shellPath); err == nil {
			return disk, nil
		}
	}
	return "", errors.New("nenhum disco do Windows com o PowerShell está montado: confira o [automount] do /etc/wsl.conf")
}

// encodeCommand é o texto como o -EncodedCommand o quer: UTF-16LE em base64.
func encodeCommand(script string) string {
	var out []byte
	for _, unit := range utf16.Encode([]rune(script)) {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return base64.StdEncoding.EncodeToString(out)
}

// shellCall roda script pelo PowerShell do disco dado, a partir dele: de uma
// pasta do Linux o PowerShell trava.
func shellCall(disk, script string, limit time.Duration) host.Call {
	return host.Call{
		Argv: []string{disk + shellPath, "-NoProfile", "-NonInteractive", "-EncodedCommand", encodeCommand(script)},
		Dir:  disk, Limit: limit,
	}
}

func lookCall(disk string) host.Call { return shellCall(disk, lookScript, lookLimit) }

// look lê o Windows inteiro numa chamada, que custa perto de um segundo. Não
// guarda a resposta: quem sabe quando ela envelhece é quem aplica, no cmd.
func (r *reader) look(ctx context.Context) (windows, error) {
	win, err := r.talk(ctx, lookScript, nil, lookLimit)
	if err != nil {
		return windows{}, fmt.Errorf("o Windows não foi conferido: %w", err)
	}
	return win, nil
}

// exitCode é o PowerShell que saiu com erro. Só o elevate dá sentido a um código.
type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("o PowerShell saiu com o código %d", int(c)) }

// talk roda um script que termina com o read.ps1 e devolve o que ele leu.
func (r *reader) talk(ctx context.Context, script string, stdin []byte, limit time.Duration) (windows, error) {
	disk, err := r.windowsDisk()
	if err != nil {
		return windows{}, err
	}
	c := shellCall(disk, script, limit)
	c.Stdin = stdin
	res, err := r.run(ctx, c)
	if err != nil {
		return windows{}, err
	}
	if res.Code != 0 {
		err = exitCode(res.Code)
		// O texto é de fora: só um número passa.
		if n, bad := strconv.ParseInt(strings.TrimSpace(string(res.Stdout)), 10, 32); bad == nil {
			err = fmt.Errorf("%w: erro %d do Windows", err, n)
		}
		return windows{}, err
	}
	return parseReply(res.Stdout)
}
