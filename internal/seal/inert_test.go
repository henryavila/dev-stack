package seal_test

import (
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/seal"
)

func TestEnvInert(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"nada ativo", "# $(id) `id`\nA=\"${B} $B \\$(id) \\\\\" # `id`\nexport B='$(id)`;'\r\nC=$B${A}\nD='x y'\n", ""},
		{"crase", "A=\"`id`\" # c\n", "A='`id`' # c\n"},
		{"comando", "export A=\"$(id)\"\r\n", "export A='$(id)'\r\n"},
		{"comando depois de barra dobrada", `A="\\$(id)"`, `A='\$(id)'`},
		{"conta", `A="$[1+1]"`, `A='$[1+1]'`},
		{"troca com padrão", `A="${B:-x}"`, `A='${B:-x}'`},
		{"operador sem aspas", "A=a;b\n", "A=\"a;b\"\n"},
		{"entrada de arquivo sem aspas", "A=a<b\n", "A=\"a<b\"\n"},
		{"barra e quebra, que o bash apaga antes de ler", "A=\"$\\\n(id)\"", "erro"},
		{"barra e quebra em CRLF", "A=\"$\\\r\n(id)\"", "erro"},
		{"barra e CR", "A=\"$\\\r(id)\"", "erro"},
		{"barra dobrada e quebra", "A=\"$\\\\\n(id)\"\n", ""},
		{"aspa solta, que o bash fecharia noutra linha", "A=it's\nB='$(id)'\n", "A=\"it's\"\nB='$(id)'\n"},
		{"barra no fim, que juntaria a linha seguinte", "A=x\\\n# $(id)\n", "A='x\\'\n# $(id)\n"},
		{"CR solto, que o bash não vê", "A=1\r# $(id)\rB=2", "A=1\n# $(id)\nB=2"},
		{"BOM, que tira o # do começo", "\xef\xbb\xbf# $(id)\nA=1\n", "# $(id)\nA=1\n"},
		{"NUL, que o bash tira", "A=\"$\x00(id)\"", "erro"},
		{"com troca da aplicação", `A="${B}$(id)"`, "erro"},
		{"com troca da aplicação, nome com ponto", `A="${B.C}"`, "erro"},
		{"com troca que o bash recusa", `A="${1B}"`, "erro"},
		{"sem forma comum", "A=\"'`id`\"", "erro"},
		{"o phpdotenv lê outra coisa: escape", "A=\"`id`\\t\"", "erro"},
		{"o phpdotenv lê outra coisa: cerquilha", "A=a#;id", "erro"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := parseEnv(t, c.text)
			got, err := e.Inert()
			if c.want == "erro" {
				wantErr(t, err, ".env: A: ")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := c.want
			if want == "" {
				want = c.text
			}
			if !holds(got.Bytes(), want) || !holds(e.Bytes(), c.text) {
				t.Fatal("bytes errados")
			}
		})
	}
}

// O bash faz a conta do valor destas ao receber a atribuição, ou no prompt
// seguinte, e a conta executa o $( ) de um índice, até entre aspas simples.
func TestInertNumbers(t *testing.T) {
	for _, key := range []string{"RANDOM", "SRANDOM", "HISTCMD", "OPTIND", "SECONDS", "MAILCHECK"} {
		text := "export " + key + "='07' # c\n"
		if got, err := parseEnv(t, text).Inert(); err != nil || !holds(got.Bytes(), text) {
			t.Errorf("%s: recusou ou mudou um número", key)
		}
		for _, value := range []string{"'a[$(id)]'", "A", "", "-1", "\"1 \""} {
			_, err := parseEnv(t, key+"="+value+"\n").Inert()
			wantErr(t, err, ".env: "+key+": ")
		}
		src := parseEnv(t, key+"=A\n")
		_, err := seal.MergeEnv(seal.Env{}, src, nil)
		wantErr(t, err, ".env: "+key+": ")
	}
	text := "RANDOM='a[$(>pwn)]'\n"
	if !runs(t, []string{text}) {
		t.Error("o bash desta máquina não executa o caso que o Inert recusa")
	}
}

// MergeEnv não leva para o destino o que o bash executaria, nem mexe no que a
// pessoa já tem lá.
func TestMergeEnvInert(t *testing.T) {
	dst := parseEnv(t, "MEU=$(date)\nA=1 # c\n")
	src := parseEnv(t, "A=\"$(id)\"\nFORA=\"${A}`id`\"\nN=`id`\n")
	got, err := seal.MergeEnv(dst, src, []string{"FORA"})
	if err != nil {
		t.Fatal(err)
	}
	if !holds(got.Bytes(), "MEU=$(date)\nA='$(id)' # c\nN='`id`'\n") {
		t.Error("bytes errados")
	}
	_, err = seal.MergeEnv(dst, src, nil)
	wantErr(t, err, ".env: FORA: ")
	// O valor cabe no cofre, mas não ao lado do comentário do destino.
	_, err = seal.MergeEnv(parseEnv(t, "A=\"1 2\" # x=\"\n"), parseEnv(t, "A=${B}\n"), nil)
	wantErr(t, err, ".env: A: ")
}

func TestEnvLimit(t *testing.T) {
	const limit = 256 << 10
	full := "A=1\n#" + strings.Repeat("x", limit-5)
	e := parseEnv(t, full)
	_, err := seal.ParseEnv(secret(full + "x"))
	wantErr(t, err, "limite")
	_, err = e.Set("A", secret("12"))
	wantErr(t, err, "limite")
	_, err = seal.MergeEnv(e, parseEnv(t, "B=1"), nil)
	wantErr(t, err, "limite")
	if _, err = e.Set("A", secret("2")); err != nil {
		t.Error("recusou o arquivo que cabe")
	}
}

// runs diz se o bash executou algum comando ao ler os textos: cada um roda
// numa pasta vazia, onde o comando de teste cria um arquivo.
func runs(t *testing.T, texts []string) bool {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	dir, empty := t.TempDir(), t.TempDir()
	var script strings.Builder
	for i, text := range texts {
		name := filepath.Join(dir, strconv.Itoa(i))
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		script.WriteString(". " + name + "\n")
	}
	cmd := exec.Command(bash, "--norc", "--noprofile")
	cmd.Dir, cmd.Env, cmd.Stdin = empty, []string{"PATH=/nada"}, strings.NewReader(script.String()+"echo fim\n")
	// O arquivo hostil pode dar erro; só não pode executar nem parar o script.
	if out, _ := cmd.Output(); !strings.HasSuffix(string(out), "fim\n") {
		t.Fatal("o bash não chegou ao fim")
	}
	left, err := os.ReadDir(empty)
	if err != nil {
		t.Fatal(err)
	}
	return len(left) > 0
}

// hostileEnvs são arquivos gerados com o que o bash trata de modo especial.
func hostileEnvs() (out []string) {
	const cmd = ">pwn"
	parts := []string{"$(" + cmd + ")", "`" + cmd + "`", "$[$(" + cmd + ")]", "${X:-$(" + cmd + ")}", ";" + cmd, "&" + cmd, "|" + cmd, "$X", "${X}", `\`, `\\`, `\$`, "'", `\"`, "$", "a", "\x00", "#"}
	for _, p := range parts {
		for _, q := range parts {
			for _, line := range []string{"KEY=\"" + p + q + "\"", "KEY=" + p + q, "KEY='" + strings.ReplaceAll(p+q, "'", "") + "'"} {
				for _, next := range []string{"\n# $(" + cmd + ")\nB='$(" + cmd + ")'\n", " # $(" + cmd + ")\r# $(" + cmd + ")\n", "\r\nB=\"it's\"\r\n"} {
					out = append(out, line+next, "\ufeff"+line+next)
				}
			}
		}
	}
	return out
}

// randomEnvs monta arquivos inteiros com pedaços soltos, sempre os mesmos.
func randomEnvs() (out []string) {
	parts := []string{"$", "$", `\`, `\`, "\n", "\n", "(>pwn)", "(>pwn)", "(", ")", "[", "]", "{", "}", "\"", "'", "`", "#", "<", ">", ";", ">pwn", " ", "a", "\r"}
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 60000 {
		text := ""
		for _, open := range []string{"KEY=\"", "B=\"", "C="} {
			text += open
			for range 1 + rnd.IntN(6) {
				text += parts[rnd.IntN(len(parts))]
			}
			text += open[len(open)-1:] + "\n"
		}
		out = append(out, strings.ReplaceAll(text, "=\n", "\n"))
	}
	return out
}

// Um bash de verdade lê o que o Inert devolve: nenhum comando roda, e o
// phpdotenv lê o mesmo de antes.
func TestInertRunsNothing(t *testing.T) {
	var raw, inert []string
	for _, text := range append(hostileEnvs(), randomEnvs()...) {
		e, err := seal.ParseEnv(secret(text))
		if err != nil {
			continue
		}
		raw = append(raw, text)
		out, err := e.Inert()
		if err != nil {
			continue
		}
		inert = append(inert, string(out.Bytes().Reveal()))
		for version, read := range phpReaders() {
			before, ok := read(strings.TrimPrefix(text, "\ufeff"))
			after, _ := read(inert[len(inert)-1])
			// Sem todas as chaves, ele já juntava linhas do arquivo original.
			if ok && len(before) == len(e.Keys()) && !maps.Equal(before, after) {
				t.Errorf("o phpdotenv %s passou a ler outro valor", version)
			}
		}
	}
	if len(inert) < 1000 {
		t.Fatalf("só %d arquivos aceitos", len(inert))
	}
	if runs(t, inert) {
		t.Error("o bash executou um comando do cofre")
	}
	if !runs(t, raw[:1]) {
		t.Error("o teste não prova nada: nem os arquivos originais executam")
	}
}
