package host_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// methods devolve os nomes dos métodos de um tipo de interface, ordenados.
func methods(t reflect.Type) []string {
	names := make([]string, t.NumMethod())
	for i := range names {
		names[i] = t.Method(i).Name
	}
	slices.Sort(names)
	return names
}

// fields devolve o nome e o tipo de cada campo de uma struct.
func fields(t reflect.Type) map[string]reflect.Type {
	m := make(map[string]reflect.Type, t.NumField())
	for i := range t.NumField() {
		f := t.Field(i)
		m[f.Name] = f.Type
	}
	return m
}

// TestReadFSSemEscrita prova que ReadFS lê e não escreve (ADR 0003, item 6).
func TestReadFSSemEscrita(t *testing.T) {
	got := methods(reflect.TypeFor[host.ReadFS]())
	want := []string{"Lstat", "ReadDir", "ReadFile", "Stat"}
	if !slices.Equal(got, want) {
		t.Errorf("ReadFS tem %q, quer %q", got, want)
	}
}

// TestFSEstendeReadFS prova que FS é o ReadFS mais a escrita.
func TestFSEstendeReadFS(t *testing.T) {
	got := methods(reflect.TypeFor[host.FS]())
	want := []string{"Lstat", "MkdirAll", "ReadDir", "ReadFile", "Remove", "Stat", "WriteFile"}
	if !slices.Equal(got, want) {
		t.Errorf("FS tem %q, quer %q", got, want)
	}
	if !reflect.TypeFor[host.FS]().Implements(reflect.TypeFor[host.ReadFS]()) {
		t.Error("FS não implementa ReadFS")
	}
}

// TestReadExecSemRun prova que o Exec de leitura não roda comando arbitrário.
func TestReadExecSemRun(t *testing.T) {
	readExec := reflect.TypeFor[host.ReadExec]()
	exec := reflect.TypeFor[host.Exec]()
	if got, want := methods(readExec), []string{"Observe"}; !slices.Equal(got, want) {
		t.Errorf("ReadExec tem %q, quer %q", got, want)
	}
	if got, want := methods(exec), []string{"Run"}; !slices.Equal(got, want) {
		t.Errorf("Exec tem %q, quer %q", got, want)
	}
	if readExec.Implements(exec) {
		t.Error("ReadExec implementa Exec")
	}
	if exec.Implements(readExec) {
		t.Error("Exec implementa ReadExec")
	}
}

// TestPortasPorFase prova que ReadPorts só tem portas de leitura e Ports,
// portas de escrita (ADR 0003, item 6; D05-37).
func TestPortasPorFase(t *testing.T) {
	if got, want := fields(reflect.TypeFor[host.ReadPorts]()), map[string]reflect.Type{
		"FS":       reflect.TypeFor[host.ReadFS](),
		"Exec":     reflect.TypeFor[host.ReadExec](),
		"Platform": reflect.TypeFor[host.ReadPlatform](),
		"Clock":    reflect.TypeFor[host.Clock](),
		"Data":     reflect.TypeFor[string](),
		"Home":     reflect.TypeFor[string](),
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("ReadPorts = %v, quer %v", got, want)
	}
	if got, want := fields(reflect.TypeFor[host.Ports]()), map[string]reflect.Type{
		"FS":       reflect.TypeFor[host.FS](),
		"Exec":     reflect.TypeFor[host.Exec](),
		"Platform": reflect.TypeFor[host.Platform](),
		"Clock":    reflect.TypeFor[host.Clock](),
		"Data":     reflect.TypeFor[string](),
		"Home":     reflect.TypeFor[string](),
		"Prompt":   reflect.TypeFor[host.Prompt](),
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("Ports = %v, quer %v", got, want)
	}
}

// TestCallResult prova os campos exatos de Call e de Result (D05-68; ADR 0026,
// item 2): toda chamada carrega o limite, e o resultado, o código e as saídas.
func TestCallResult(t *testing.T) {
	cases := []struct {
		name string
		typ  reflect.Type
		want map[string]reflect.Type
	}{
		{
			name: "Call",
			typ:  reflect.TypeFor[host.Call](),
			want: map[string]reflect.Type{
				"Argv":  reflect.TypeFor[[]string](),
				"Limit": reflect.TypeFor[time.Duration](),
				"Dir":   reflect.TypeFor[string](),
				"Env":   reflect.TypeFor[[]string](),
				"Stdin": reflect.TypeFor[[]byte](),
				"Root":  reflect.TypeFor[bool](),
				"TTY":   reflect.TypeFor[bool](),
			},
		},
		{
			name: "Result",
			typ:  reflect.TypeFor[host.Result](),
			want: map[string]reflect.Type{
				"Code":   reflect.TypeFor[int](),
				"Stdout": reflect.TypeFor[[]byte](),
				"Stderr": reflect.TypeFor[[]byte](),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fields(tc.typ); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("%s = %v, quer %v", tc.name, got, tc.want)
			}
		})
	}
}

// TestErros prova que os erros das portas são distintos e
// reconhecíveis por errors.Is.
func TestErros(t *testing.T) {
	all := []struct {
		name string
		err  error
	}{
		{"ErrNoLimit", host.ErrNoLimit},
		{"ErrUndeclared", host.ErrUndeclared},
		{"ErrOverLimit", host.ErrOverLimit},
		{"ErrLimit", host.ErrLimit},
		{"ErrRootDenied", host.ErrRootDenied},
		{"ErrNoRoot", host.ErrNoRoot},
	}
	for i, a := range all {
		if a.err == nil {
			t.Errorf("%s é nulo", a.name)
			continue
		}
		if wrapped := fmt.Errorf("x: %w", a.err); !errors.Is(wrapped, a.err) {
			t.Errorf("%s não é reconhecido por errors.Is no embrulho", a.name)
		}
		for j, b := range all {
			if i != j && errors.Is(a.err, b.err) {
				t.Errorf("%s casa com %s", a.name, b.name)
			}
		}
	}
}

// TestClockLock prova os métodos exatos de Clock, Lock e Lease (ADR 0026,
// item 2): não há Acquire com espera nem Join.
func TestClockLock(t *testing.T) {
	cases := []struct {
		name string
		typ  reflect.Type
		want []string
	}{
		{"Clock", reflect.TypeFor[host.Clock](), []string{"Now"}},
		{"Lock", reflect.TypeFor[host.Lock](), []string{"TryAcquire"}},
		{"Lease", reflect.TypeFor[host.Lease](), []string{"Release"}},
		{"Prompt", reflect.TypeFor[host.Prompt](), []string{"Confirm", "Interactive", "Secret"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := methods(tc.typ); !slices.Equal(got, tc.want) {
				t.Errorf("%s tem %q, quer %q", tc.name, got, tc.want)
			}
		})
	}
}

// TestBusyError prova que a trava ocupada é reconhecível e diz o dono.
func TestBusyError(t *testing.T) {
	err := fmt.Errorf("x: %w", &host.BusyError{Holder: domain.CommandInstall})
	var busy *host.BusyError
	if !errors.As(err, &busy) || busy.Holder != domain.CommandInstall {
		t.Fatalf("errors.As = %+v", busy)
	}
	if !strings.Contains(busy.Error(), string(domain.CommandInstall)) {
		t.Errorf("mensagem %q não diz o dono", busy.Error())
	}
}

// Sem o nome do dono, a mensagem diz que ele é desconhecido.
func TestBusyErrorSemDono(t *testing.T) {
	var busy host.BusyError
	if got := busy.Error(); got != "trava ocupada: dono desconhecido" {
		t.Errorf("Error() = %q", got)
	}
}
