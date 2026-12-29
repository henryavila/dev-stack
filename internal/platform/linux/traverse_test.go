package linux

import (
	"context"
	"errors"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func TestParseACL(t *testing.T) {
	const head, tail = "user::rwx\n", "other::---\n\n"
	for name, c := range map[string]struct {
		out  string
		want bool
	}{
		"outros":              {"user::rwx\ngroup::r-x\nother::r-x\n", true},
		"fechada":             {head + "group::r-x\n" + tail, false},
		"usuario":             {head + "user:www-data:--x\ngroup::---\nmask::--x\n" + tail, true},
		"mascara_corta":       {head + "user:www-data:--x\t\t#effective:---\ngroup::r-x\t\t#effective:r--\nmask::r--\n" + tail, false},
		"mascara_corta_pouco": {head + "user:www-data:rwx\t\t#effective:--x\nmask::--x\n" + tail, true},
		"usuario_antes":       {head + "user:www-data:r--\nmask::r-x\nother::r-x\n", false},
		"grupo":               {head + "group::---\ngroup:www-data:r-x\nmask::r-x\n" + tail, true},
		"grupo_antes":         {head + "group::---\ngroup:www-data:r--\nmask::r-x\nother::--x\n", false},
		"outro_usuario":       {head + "user:www-data2:--x\nmask::--x\n" + tail, false},
		"so_o_padrao":         {head + "group::---\nother::---\ndefault:user:www-data:r-x\ndefault:other::r-x\n", false},
	} {
		if got, err := parseACL(c.out); err != nil || got != c.want {
			t.Errorf("%s = %v, %v", name, got, err)
		}
	}
	for _, out := range []string{"", "user::rwx\n", "lixo\n"} {
		_, err := parseACL(out)
		checkErr(t, err, "não disse")
	}
}

func TestCanTraverse(t *testing.T) {
	ctx := context.Background()
	exec := testkit.NewExec([]testkit.Step{step("getfacl -cp /casa/x", 0, "other::--x\n"), step("getfacl -cp /casa/x", 1, "")})
	ro := NewRead(host.ReadPorts{FS: testkit.NewFS().ReadOnly(), Exec: exec.Read(Observations())})
	if open, err := ro.CanTraverse(ctx, "/casa/x/"); !open || err != nil {
		t.Errorf("= %v, %v", open, err)
	}
	_, err := ro.CanTraverse(ctx, "/casa/x")
	checkErr(t, err, "pacote acl", "código 1")
	for _, argv := range [][]string{{"getfacl", "-R", "/x"}, {"setfacl", "-m", "u:www-data:x", "/x"}} {
		if _, ok := domain.Match(Observations(), argv); ok {
			t.Errorf("a declaração aceita %q", argv)
		}
	}
}

// Só a falta do programa, com o pacote dele fora do host, é "ainda não
// atravessa". O texto é o do Exec real.
func TestCanTraverseSemOPrograma(t *testing.T) {
	missing := errors.New(`programa "getfacl": executable file not found in $PATH`)
	acl := func(code int, err error) testkit.Step {
		return testkit.Step{Call: aclCall("/casa/x"), Result: host.Result{Code: code}, Err: err}
	}
	pkg := func(code int, out string) testkit.Step {
		return testkit.Step{Call: packageCall("acl"), Result: host.Result{Code: code, Stdout: []byte(out)}}
	}
	for name, c := range map[string]struct {
		steps []testkit.Step
		left  int // passos que não podem ser chamados
		err   []string
	}{
		"sem_o_pacote":    {[]testkit.Step{acl(0, missing), pkg(1, "")}, 0, nil},
		"pacote_metade":   {[]testkit.Step{acl(0, missing), pkg(0, "unpacked 2.3.2-2\n")}, 0, nil},
		"com_o_pacote":    {[]testkit.Step{acl(0, missing), pkg(0, "installed 2.3.2-2\n")}, 0, []string{"pacote acl", "not found"}},
		"dpkg_falha":      {[]testkit.Step{acl(0, missing), pkg(2, "")}, 0, []string{"pacote acl", "not found"}},
		"prazo":           {[]testkit.Step{acl(0, host.ErrLimit), pkg(1, "")}, 1, []string{host.ErrLimit.Error()}},
		"leitura":         {[]testkit.Step{acl(1, nil), pkg(1, "")}, 1, []string{"código 1"}},
		"saida_ilegivel":  {[]testkit.Step{acl(0, nil), pkg(1, "")}, 1, []string{"não disse"}},
		"nao_e_permitido": {[]testkit.Step{acl(126, nil), pkg(1, "")}, 1, []string{"código 126"}},
	} {
		exec := testkit.NewExec(c.steps)
		ro := NewRead(host.ReadPorts{FS: testkit.NewFS().ReadOnly(), Exec: exec.Read(Observations())})
		open, err := ro.CanTraverse(context.Background(), "/casa/x")
		if open || len(exec.Rest()) != c.left {
			t.Errorf("%s = %v, sobrou %+v", name, open, exec.Rest())
		}
		checkErr(t, err, c.err...)
	}
}

func TestAllowTraverse(t *testing.T) {
	ctx := context.Background()
	const closed, open = "user::rwx\nother::---\n", "user::rwx\nother::--x\n"
	acl := func(out string) testkit.Step { return step("getfacl -cp /casa/x", 0, out) }
	set := func(code int) testkit.Step { return rooted("setfacl -m u:www-data:x /casa/x", code, "") }
	for name, c := range map[string]struct {
		steps []testkit.Step
		link  string
		err   []string
	}{
		"abre":      {[]testkit.Step{acl(closed), set(0)}, "", nil},
		"ja_aberta": {[]testkit.Step{acl(open)}, "", nil},
		"falha":     {[]testkit.Step{acl(closed), set(1)}, "", []string{"atravessar /casa/x", "código 1"}},
		"link":      {[]testkit.Step{acl(closed)}, "/casa/x", []string{"é um link"}},
	} {
		t.Run(name, func(t *testing.T) {
			p, _, files := newTest(t, c.steps...)
			withDirs(t, files, "/casa/x")
			p.files = linkFS{FS: files, link: c.link}
			checkErr(t, p.AllowTraverse(ctx, "/casa/x/"), c.err...)
		})
	}
}
