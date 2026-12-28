package real

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Exec é a implementação real de host.Exec (ADR 0026, item 3). Cada processo
// roda em grupo próprio, menos o da chamada com TTY, que fica no do terminal e
// é encerrado sozinho. Nos outros, sem root, o limite ou o cancelamento encerra
// o grupo inteiro; com root, nenhum sinal sai daqui: quem encerra é o timeout, e
// um neto que ignora o SIGTERM pode sobreviver (ADR 0010).
type Exec struct {
	env []string
	run runner // runProc; os testes deste pacote o trocam
	tty string // ttyPath; os testes deste pacote o trocam
}

// runner roda cmd e devolve o código de saída. Com hold, não manda sinal: só volta
// quando o processo terminou, ou quando o limite passou e ele continua vivo.
type runner func(ctx context.Context, cmd *exec.Cmd, limit time.Duration, hold bool) (int, error)

var _ host.Exec = (*Exec)(nil)

// NewExec recebe o ambiente base dos processos. O do processo atual nunca é
// herdado: com env vazio, o filho roda sem variável nenhuma.
func NewExec(env []string) *Exec {
	return &Exec{env: slices.Clone(env), run: runProc, tty: ttyPath}
}

// Run roda c e devolve o código de saída em Result.Code; código diferente de
// zero não é erro. Numa falha, o Result volta vazio, menos no comando de root
// que o timeout não conseguiu rodar. Com root, o cancelamento não interrompe o
// comando: o Run só volta quando ele acabar, ou no limite de fora.
func (e *Exec) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if c.Limit <= 0 {
		return host.Result{}, host.ErrNoLimit
	}
	if err := ctx.Err(); err != nil {
		return host.Result{}, err
	}
	if err := checkProgram(c.Argv, c.Root); err != nil {
		return host.Result{}, err
	}
	if c.TTY && (c.Root || c.Stdin != nil) {
		return host.Result{}, errors.New("chamada com TTY não leva Root nem Stdin")
	}
	if c.Root {
		return e.runRoot(ctx, c)
	}
	return e.start(ctx, c, c.Limit)
}

// checkProgram recusa o argv sem programa, o caminho relativo e o nome com "-"
// na frente, que o timeout leria como opção. Em root recusa também o nome com
// "=", só como defesa: hoje ele vem depois do timeout, que não o lê como
// variável; logo depois do sudo, seria uma.
// escolha do executor: caminho com barra só vale absoluto; o relativo mudaria
// de programa conforme a pasta.
func checkProgram(argv []string, root bool) error {
	if len(argv) == 0 || argv[0] == "" {
		return errors.New("chamada sem programa")
	}
	if strings.HasPrefix(argv[0], "-") || (root && strings.Contains(argv[0], "=")) {
		return fmt.Errorf("programa %q: o nome seria lido como opção ou variável", argv[0])
	}
	if strings.Contains(argv[0], "/") && !filepath.IsAbs(argv[0]) {
		return fmt.Errorf("programa %q com caminho relativo: use o nome ou o caminho absoluto", argv[0])
	}
	return nil
}

func (e *Exec) start(ctx context.Context, c host.Call, limit time.Duration) (host.Result, error) {
	path, err := e.lookup(c.Argv[0])
	if err != nil {
		return host.Result{}, err
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(path)
	cmd.Args = slices.Clone(c.Argv)
	cmd.Dir = c.Dir
	// Nunca nil: com nil, o os/exec herdaria o ambiente do processo.
	cmd.Env = append(append([]string{}, e.env...), c.Env...)
	if c.Stdin != nil {
		cmd.Stdin = bytes.NewReader(c.Stdin)
	}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if c.TTY {
		detach, err := attach(cmd, e.tty)
		if err != nil {
			return host.Result{}, err
		}
		defer detach()
	}
	code, err := e.run(ctx, cmd, limit, c.Root)
	if err != nil {
		// Os buffers ficam de fora: um processo que não morreu ainda escreve neles.
		return host.Result{}, err
	}
	return host.Result{Code: code, Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}, nil
}

// lookup acha o programa no PATH do construtor, nunca no do processo nem no de
// Call.Env. Componente vazio ou relativo é pulado: ele acharia o programa na
// pasta atual.
func (e *Exec) lookup(name string) (string, error) {
	if filepath.IsAbs(name) {
		return name, nil
	}
	var path string
	for _, kv := range e.env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v // a última vence, como no ambiente do filho
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		// Com caminho absoluto, o LookPath só confere se é executável.
		if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("programa %q: %w", name, exec.ErrNotFound)
}

const (
	rootMargin  = 10 * time.Second // folga do limite de fora sobre o do timeout
	codeTimeout = 124              // o timeout encerrou o comando com SIGTERM
	codeKilled  = 128 + 9          // o timeout precisou do SIGKILL, que também o mata

	// 125: o timeout falhou; 126: o programa não é executável; 127: não existe.
	codeNotRunMin, codeNotRunMax = 125, 127
)

// runRoot roda c por sudo. Quem encerra o comando no limite é o timeout, que roda
// como root: um sinal daqui mataria só o sudo. A conferência também não recebe
// sinal; ela não muda o host, e a que ficar presa não segura nada.
func (e *Exec) runRoot(ctx context.Context, c host.Call) (host.Result, error) {
	if len(c.Env) > 0 {
		return host.Result{}, errors.New("chamada de root com Env: o sudo descartaria as variáveis")
	}
	probe := host.Call{Argv: []string{"sudo", "-n", "true"}, Root: true}
	res, err := e.start(ctx, probe, min(c.Limit, rootMargin))
	if ctxErr := ctx.Err(); ctxErr != nil {
		if err == nil || errors.Is(err, ctxErr) {
			return host.Result{}, cmp.Or(err, ctxErr)
		}
		// A conferência falhou antes do cancelamento; o erro dela traz o pid, se o
		// processo não encerrou.
		return host.Result{}, fmt.Errorf("%w: %w", ctxErr, err)
	}
	if err != nil {
		return host.Result{}, fmt.Errorf("%w: %w", host.ErrNoRoot, err)
	}
	if res.Code != 0 {
		return host.Result{}, host.ErrNoRoot
	}
	secs := c.Limit / time.Second
	if c.Limit%time.Second != 0 {
		secs++
	}
	call := c
	call.Argv = append([]string{"sudo", "-n", "--", "timeout", "--signal=TERM", "--kill-after=5s",
		fmt.Sprintf("%ds", secs)}, c.Argv...)
	begin := time.Now()
	res, err = e.start(ctx, call, max(c.Limit, c.Limit+rootMargin)) // o max cobre o estouro do inteiro
	if err != nil {
		return host.Result{}, err
	}
	// escolha do executor: o ADR só cita o 124, mas o comando que ignora o
	// SIGTERM sai 137. Antes do limite, 137 é do próprio comando.
	if res.Code == codeTimeout || (res.Code == codeKilled && time.Since(begin) >= c.Limit) {
		return host.Result{}, host.ErrLimit
	}
	if res.Code >= codeNotRunMin && res.Code <= codeNotRunMax {
		return res, fmt.Errorf("o comando de root não rodou: código %d", res.Code)
	}
	return res, nil
}

type readExec struct {
	exec *Exec
	decl []domain.Observation
}

// NewReadExec devolve a porta de leitura sobre e, presa à declaração.
func NewReadExec(e *Exec, decl []domain.Observation) host.ReadExec {
	return readExec{exec: e, decl: slices.Clone(decl)}
}

// Observe recusa antes de criar processo, na ordem do fake do testkit: sem
// limite, root, não declarado e acima do declarado.
func (r readExec) Observe(ctx context.Context, c host.Call) (host.Result, error) {
	if c.Limit <= 0 {
		return host.Result{}, host.ErrNoLimit
	}
	if c.Root {
		return host.Result{}, host.ErrRootDenied
	}
	limit, ok := domain.Match(r.decl, c.Argv)
	if !ok {
		return host.Result{}, host.ErrUndeclared
	}
	if c.Limit > limit {
		return host.Result{}, host.ErrOverLimit
	}
	if c.TTY {
		return host.Result{}, fmt.Errorf("%w: TTY", host.ErrUndeclared)
	}
	// escolha do executor: o PATH trocado não muda o programa achado, mas
	// mudaria os que ele chama (o interpretador de um script, por exemplo).
	if slices.ContainsFunc(c.Env, func(kv string) bool { return strings.HasPrefix(kv, "PATH=") }) {
		return host.Result{}, fmt.Errorf("%w: Env troca o PATH", host.ErrUndeclared)
	}
	return r.exec.Run(ctx, c)
}
