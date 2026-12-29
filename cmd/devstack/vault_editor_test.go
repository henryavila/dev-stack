package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// accept faz a pessoa da lista já ser conhecida desta máquina.
func (d desk) accept(t *testing.T) {
	t.Helper()
	was := fileText(t, d.dir+"/.env")
	putFile(t, d.dir+"/.env", was+"ACEITA=1\n")
	tty := d.start(t, "vault", "capture")
	tty.answer(t, "Aceitar a lista assim?", "s")
	tty.answer(t, "Fazer o commit", "n")
	if code := tty.end(t); code != 1 {
		t.Fatalf("aceitar: %d %s", code, tty.out)
	}
	d.git(t, d.clone(t), "checkout", "-q", "--", ".")
	putFile(t, d.dir+"/.env", was)
}

// console é o binário num terminal de verdade, que o script(1) abre; o teste é a
// pessoa.
type console struct {
	cmd    *exec.Cmd
	keys   io.Writer
	screen *screen
	from   int           // até onde a tela já foi respondida
	out    *bytes.Buffer // stdout e stderr, depois do end
	all    string        // tudo o que o terminal mostrou, depois do end
	files  string        // o pid e a saída
}

// screen junta o que o terminal mostra, com a leitura no meio.
type screen struct {
	mu   sync.Mutex
	text strings.Builder
}

func (s *screen) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.Write(b)
}

func (s *screen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.String()
}

// start roda o binário com o editor ed, um script da bin do sandbox. A saída vai
// para um arquivo, e só a pergunta e o editor ficam no terminal.
func (d desk) start(t *testing.T, args ...string) *console {
	t.Helper()
	if _, err := os.Stat(d.bin + "/ed"); err != nil {
		d.program(t, "ed", "exit 0\n")
	}
	c := &console{screen: &screen{}, out: &bytes.Buffer{}, files: t.TempDir()}
	line := fmt.Sprintf("echo $$ > %[1]s/novo && mv %[1]s/novo %[1]s/pid && exec %[2]s %[3]s > %[1]s/out 2>&1",
		c.files, binary(nil).bin, strings.Join(args, " "))
	c.cmd = exec.Command("script", "-qefc", line, "/dev/null")
	c.cmd.Env = append(slices.Clone(d.env), "EDITOR=ed  -x", "TERM=xterm-teste")
	c.cmd.Dir, c.cmd.Stdout, c.cmd.Stderr = d.dir, c.screen, c.screen
	keys, err := c.cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	c.keys = keys
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.cmd.Process.Kill() })
	return c
}

// answer espera a pergunta aparecer no terminal e responde.
func (c *console) answer(t *testing.T, question, reply string) {
	t.Helper()
	waitFor(t, "a pergunta "+question, func() bool {
		at := strings.Index(c.screen.String()[c.from:], question)
		if at >= 0 {
			c.from += at + len(question)
		}
		return at >= 0
	})
	if _, err := io.WriteString(c.keys, reply+"\r"); err != nil {
		t.Fatal(err)
	}
}

// signal manda o sinal ao devstack, e não ao terminal.
func (c *console) signal(t *testing.T, sig os.Signal) {
	t.Helper()
	if err := readPID(t, c.files+"/pid").Signal(sig); err != nil {
		t.Fatal(err)
	}
}

func (c *console) end(t *testing.T) int {
	t.Helper()
	wait(t, c.cmd)
	c.out.WriteString(fileText(t, c.files+"/out"))
	c.all = c.screen.String()
	return c.cmd.ProcessState.ExitCode()
}

// Com terminal: o editor recebe um arquivo por item numa pasta 0700, a pessoa vê a
// diferença, aceita a pessoa nova e responde o commit e o push. A pasta sai inteira.
func TestBinarioVaultEditor(t *testing.T) {
	d := newDesk(t, "A=1\nB=1\n")
	d.link(t, "stat")
	putFile(t, d.dir+"/.env", "A=2\nB=1\n")
	d.program(t, "ed", "for last; do :; done\n{ echo \"$1 $# $TERM\"; stat -c %a \"$last\" \"${last%/*}\"; echo \"$last\"; } > "+d.root+"/visto\n"+
		"echo sobra > \"${last%/*}/.x.swp\"; mkdir \"${last%/*}/d\"; echo x > \"${last%/*}/d/y~\"\n"+
		"printf 'A=2\\nB="+valueSentinel+"\\n' > \"$last\"\n")
	tty := d.start(t, "vault", "capture")
	tty.answer(t, shortPrint(d.id.Recipient().String()), "")
	if code := tty.end(t); code != 1 || !strings.Contains(tty.out.String(), "não foi aceito") {
		t.Fatalf("Enter vale não: %d %s", code, tty.out)
	}
	d.clean(t, tty.out.String(), tty.all)
	if d.output(t, d.clone(t), "status", "--porcelain") != "" {
		t.Error("cifrou para quem não foi aceito")
	}
	tty = d.start(t, "vault", "capture")
	tty.answer(t, "Aceitar a lista assim?", "s")
	tty.answer(t, "Fazer o commit", "s")
	tty.answer(t, "Enviar", "s")
	code := tty.end(t)
	d.clean(t, tty.out.String(), tty.all)
	if code != 0 || !strings.Contains(tty.out.String(), "A: mudou, B: mudou") {
		t.Errorf("%d %s", code, tty.out)
	}
	if got := d.published(t); got != "A=2\nB="+valueSentinel+"\n" {
		t.Errorf("cofre = %q", got)
	}
	seen := strings.Split(fileText(t, d.root+"/visto"), "\n")
	if seen[0] != "-x 2 xterm-teste" || seen[1] != "600" || seen[2] != "700" || !strings.HasPrefix(seen[3], d.data+"/tmp/vault-") {
		t.Errorf("o editor viu %q", seen)
	}
	if fileText(t, d.dir+"/.env") != "A=2\nB=1\n" {
		t.Error("a captura mudou o destino")
	}
}

// O edit parte do cofre: a edição do destino não entra.
func TestBinarioVaultEdit(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	putFile(t, d.dir+"/.env", "A=9\n")
	d.program(t, "ed", "echo N="+valueSentinel+" >> \"$2\"\n")
	tty := d.start(t, "vault", "edit", "--commit", "--push")
	if code := tty.end(t); code != 0 || !strings.Contains(tty.out.String(), "N: nova") {
		t.Fatalf("%d %s", code, tty.out)
	}
	d.clean(t, tty.out.String())
	if got := d.published(t); got != "A=1\nN="+valueSentinel+"\n" || fileText(t, d.dir+"/.env") != "A=9\n" {
		t.Errorf("cofre = %q", got)
	}
}

// O texto que não se lê volta ao editor, com o que a pessoa digitou.
func TestBinarioVaultEditorDeNovo(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	d.link(t, "grep")
	d.program(t, "ed", "if grep -q ruim \"$2\"; then echo A=2 > \"$2\"; else echo 'A = ruim "+valueSentinel+"' > \"$2\"; fi\n")
	tty := d.start(t, "vault", "edit", "--commit", "--push")
	tty.answer(t, "abrir o editor de novo?", "s")
	if code := tty.end(t); code != 0 {
		t.Fatalf("%d %s", code, tty.out)
	}
	tty2 := d.start(t, "vault", "edit", "--commit", "--push")
	tty2.answer(t, "abrir o editor de novo?", "n")
	if code := tty2.end(t); code != 1 || d.published(t) != "A=2\n" {
		t.Errorf("%d %s", code, tty2.out)
	}
	d.clean(t, tty.out.String(), tty.all, tty2.out.String(), tty2.all)
}

// Editor que sai com erro, sinal com o editor aberto e processo morto: nada vai para
// o cofre, e o rascunho não fica. O do morto não é lido por outros e sai na vez
// seguinte, sem tocar no que não é do devstack.
func TestBinarioVaultRascunho(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	putFile(t, d.dir+"/.env", "A="+valueSentinel+"\n")
	d.program(t, "ed", "echo lixo > \"$2~\"; exit 1\n")
	tty := d.start(t, "vault", "capture")
	if code := tty.end(t); code != 1 || !strings.Contains(tty.out.String(), "código 1") {
		t.Errorf("editor com erro: %d %s", code, tty.out)
	}
	d.clean(t, tty.out.String())
	d.link(t, "sleep")
	pid := d.root + "/pid"
	d.program(t, "ed", "echo $$ > "+pid+".tmp; mv "+pid+".tmp "+pid+"; exec sleep 60\n")
	for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGKILL} {
		tty := d.start(t, "vault", "capture")
		editor := readPID(t, pid)
		if err := os.Remove(pid); err != nil {
			t.Fatal(err)
		}
		tty.signal(t, sig)
		code := tty.end(t)
		if sig != syscall.SIGKILL {
			if code != 2 {
				t.Errorf("%v: %d %s", sig, code, tty.out)
			}
			waitFor(t, "o editor morrer", func() bool { return !alive(editor) })
			d.clean(t, tty.out.String())
			continue
		}
		_ = editor.Kill()
		left, err := filepath.Glob(d.data + "/tmp/vault-*")
		if err != nil || len(left) != 1 || mode(t, left[0]) != 0o700|fs.ModeDir {
			t.Fatalf("rascunho do morto = %q, %v", left, err)
		}
	}
	putFile(t, d.data+"/tmp/outro/x", "1")
	putFile(t, d.root+"/fora/x", "1")
	if err := os.Symlink(d.root+"/fora", d.data+"/tmp/vault-link"); err != nil {
		t.Fatal(err)
	}
	if code, out, errb := d.run(t, d.dir, "vault", "apply"); code != 0 {
		t.Errorf("%d %s%s", code, out, errb)
	}
	if left, _ := filepath.Glob(d.data + "/tmp/*"); len(left) != 1 || left[0] != d.data+"/tmp/outro" || fileText(t, d.root+"/fora/x") != "1" {
		t.Errorf("sobrou %q", left)
	}
	if d.output(t, d.clone(t), "status", "--porcelain") != "" {
		t.Error("gravou no cofre")
	}
}

// Quem não quer o commit recebe a pasta e os comandos, e a captura seguinte avisa em
// vez de gravar por cima ou descartar.
func TestBinarioVaultSemCommit(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	putFile(t, d.dir+"/.env", "A="+valueSentinel+"\n")
	tty := d.start(t, "vault", "capture")
	tty.answer(t, "Fazer o commit", "n")
	clone := d.clone(t)
	if code := tty.end(t); code != 1 || !strings.Contains(tty.out.String(), "git commit") || !strings.Contains(tty.out.String(), clone) {
		t.Errorf("%d %s", code, tty.out)
	}
	sealed := fileText(t, clone+"/fixture-a.age")
	if code, items := d.both(t, "vault", "capture", "--commit", "--push"); code != 1 || items["vault capture"].State != "action" {
		t.Errorf("com o clone mexido: %d %+v", code, items)
	}
	if fileText(t, clone+"/fixture-a.age") != sealed || d.output(t, clone, "status", "--porcelain") != "M fixture-a.age" {
		t.Error("o que estava no clone mudou")
	}
	d.git(t, clone, "commit", "-qam", "à mão")
	if code, items := d.both(t, "vault", "capture", "--commit"); code != 1 || !strings.Contains(items["vault capture"].Detail, "git push") {
		t.Errorf("com commit sem envio: %d %+v", code, items)
	}
	d.git(t, clone, "push", "-q", "origin", "HEAD")
	if code, items := d.both(t, "vault", "capture", "--commit", "--push"); code != 0 {
		t.Errorf("depois do push: %d %+v", code, items)
	}
}

// O TERM vai só para o editor, e o agente de chaves só para o git commit, que a pessoa
// pode assinar com ele. Com --json, a pergunta mostra a mudança, que só sai no fim.
func TestBinarioVaultAmbiente(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	log := d.root + "/ambiente"
	line := "echo \"$* TERM=$TERM AGENTE=$SSH_AUTH_SOCK\" >> " + log + "\n"
	d.program(t, "git", line+"exec "+git+" \"$@\"\n")
	d.program(t, "ed", line)
	d.env = append(d.env, "SSH_AUTH_SOCK=/soquete")
	putFile(t, d.dir+"/.env", "A=2\n")
	tty := d.start(t, "vault", "capture", "--json")
	tty.answer(t, "env: A: mudou. Fazer o commit", "s")
	tty.answer(t, "Enviar", "s")
	if code := tty.end(t); code != 0 {
		t.Fatalf("%d %s", code, tty.out)
	}
	if it := itemsOf(t, tty.out.String())[envID]; it.Detail != "A: mudou" {
		t.Errorf("item = %+v", it)
	}
	commits, editors := 0, 0
	for _, call := range strings.Split(strings.TrimSpace(fileText(t, log)), "\n") {
		want := " TERM= AGENTE="
		switch {
		case strings.Contains(call, " commit --quiet "):
			want, commits = want+"/soquete", commits+1
		case strings.HasPrefix(call, "-x "):
			want, editors = " TERM=xterm-teste AGENTE=", editors+1
		}
		if !strings.HasSuffix(call, want) {
			t.Errorf("chamada %q, quer %q", call, want)
		}
	}
	if commits != 1 || editors != 1 {
		t.Errorf("%d commits e %d editores", commits, editors)
	}
}
