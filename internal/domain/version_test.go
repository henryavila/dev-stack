package domain_test

import (
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

func mustVersion(t *testing.T, s string) domain.Version {
	t.Helper()
	v, err := domain.ParseVersion(s)
	if err != nil {
		t.Fatalf("ParseVersion(%q) = %v", s, err)
	}
	return v
}

func mustRange(t *testing.T, s string) domain.Range {
	t.Helper()
	r, err := domain.ParseRange(s)
	if err != nil {
		t.Fatalf("ParseRange(%q) = %v", s, err)
	}
	return r
}

func TestParseRange(t *testing.T) {
	cases := []struct {
		in, min, below, text string
	}{
		// ^0.3 e ^8 primeiro: são os que se erra de cabeça.
		{"^0.3", "0.3", "0.4", ">=0.3 <0.4"},
		{"^8", "8", "9", ">=8 <9"},
		{"^8.3", "8.3", "9", ">=8.3 <9"},
		{"^0", "0", "1", ">=0 <1"},
		{"^0.0", "0.0", "0.1", ">=0.0 <0.1"},
		{"^0.0.3", "0.0.3", "0.0.4", ">=0.0.3 <0.0.4"},
		{"8", "8", "9", ">=8 <9"},
		{"8.3", "8.3", "8.4", ">=8.3 <8.4"},
		{"8.3.x", "8.3", "8.4", ">=8.3 <8.4"},
		{"8.x", "8", "9", ">=8 <9"},
		{"8.0.5", "8.0.5", "8.0.6", ">=8.0.5 <8.0.6"},
		{"~8.3.0", "8.3.0", "8.4", ">=8.3.0 <8.4"},
		{">=22", "22", "", ">=22"},
		{"<23", "", "23", "<23"},
		{">=22 <23", "22", "23", ">=22 <23"},
		{">=22,<23", "22", "23", ">=22 <23"},
		{">=22, <23", "22", "23", ">=22 <23"},
		{"<23 >=22", "22", "23", ">=22 <23"},
		{">=0.1 <1", "0.1", "1", ">=0.1 <1"},
		{"v22", "22", "23", ">=22 <23"},
		{"^v0.3", "0.3", "0.4", ">=0.3 <0.4"},
		{"~v8.3.0", "8.3.0", "8.4", ">=8.3.0 <8.4"},
		{">=v22 <v23", "22", "23", ">=22 <23"},
		{"", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			r := mustRange(t, c.in)
			if min, below := r.Bounds(); min != c.min || below != c.below {
				t.Errorf("Bounds() = %q, %q; quer %q, %q", min, below, c.min, c.below)
			}
			if r.String() != c.text {
				t.Errorf("String() = %q, quer %q", r.String(), c.text)
			}
			if again := mustRange(t, r.String()); again != r {
				t.Errorf("ParseRange(%q) = %v, quer a mesma faixa", r.String(), again)
			}
		})
	}
}

func TestParseRangeErro(t *testing.T) {
	const pin = "fixe a versão no TOML"
	cases := []struct{ in, hint string }{
		{"~8.3", "~8.3.0"},
		{"~v8.3", "~8.3.0"},
		{"~8", pin},
		{"~8.3.0.1", pin},
		{"8 || 9", pin},
		{"^8||^9", pin},
		{"8 - 9", pin},
		{"8.0.0-rc1", pin},
		{"*", pin},
		{"8.*", pin},
		{">22", pin},
		{"<=23", pin},
		{"=8", pin},
		{">= 22", pin},
		{"lts/*", pin},
		{"latest", pin},
		{" ", pin},
		{" 8", pin},
		{"8 ", pin},
		{"8 9", pin},
		{"v", pin},
		{"vv8", pin},
		{"x", pin},
		{"8.x.x", pin},
		{"8.3.0.1.x", pin},
		{"^8.x", pin},
		{">=22 >=23", pin},
		{"<22 <23", pin},
		{">=22 23", pin},
		{">=22 <23 <24", pin},
		{">=22 ^8", pin},
		{"^8 <23", pin},
		{">=22,,<23", pin},
		{">=22,", pin},
		{">=23 <22", pin},
		{">=22 <22.0", pin},
		{"<0", pin},
		{"<0.0", pin},
		{"999999999", pin},
		{"^999999999", pin},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			r, err := domain.ParseRange(c.in)
			if err == nil {
				t.Fatalf("ParseRange(%q) = %q, quer erro", c.in, r)
			}
			if !strings.Contains(err.Error(), c.hint) {
				t.Errorf("erro %q sem a dica %q", err, c.hint)
			}
		})
	}
}

func TestParseVersion(t *testing.T) {
	for _, s := range []string{"0", "8", "8.0", "8.0.5", "1.2.3.4", "999999999"} {
		if got := mustVersion(t, s).String(); got != s {
			t.Errorf("String() = %q, quer %q", got, s)
		}
	}
	bad := []string{
		"", " ", " 8", "8 ", "+8", "-8", "8a", "v8", "8.x", ".8", "8.", "8..0",
		"1.2.3.4.5", "1000000000", "8.1000000000", "8,0",
	}
	for _, s := range bad {
		if v, err := domain.ParseVersion(s); err == nil {
			t.Errorf("ParseVersion(%q) = %q, quer erro", s, v)
		}
	}
}

// O zero à esquerda é decimal, e não octal.
func TestParseVersionZeroAEsquerda(t *testing.T) {
	for in, want := range map[string]string{"08": "8", "8.03": "8.3", "010": "10"} {
		if got := mustVersion(t, in).String(); got != want {
			t.Errorf("ParseVersion(%q) = %q, quer %q", in, got, want)
		}
	}
}

func TestVersionCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"8", "8.0", 0},
		{"8", "8.0.0.0", 0},
		{"8", "8.0.1", -1},
		{"8.3", "8.3.99", -1},
		{"8.10", "8.9", 1},
		{"10", "9", 1},
		{"1.2.3.4", "1.2.3.5", -1},
	}
	for _, c := range cases {
		a, b := mustVersion(t, c.a), mustVersion(t, c.b)
		if got := a.Compare(b); got != c.want {
			t.Errorf("%s.Compare(%s) = %d, quer %d", c.a, c.b, got, c.want)
		}
		if got := b.Compare(a); got != -c.want {
			t.Errorf("%s.Compare(%s) = %d, quer %d", c.b, c.a, got, -c.want)
		}
	}
}

func TestRangeContains(t *testing.T) {
	cases := []struct {
		rng, version string
		want         bool
	}{
		{"8.3", "8.3", true},
		{"8.3", "8.3.0", true},
		{"8.3", "8.3.99", true},
		{"8.3", "8.4", false},
		{"8.3", "8.2.99", false},
		{">=22", "999", true},
		{">=22", "21.9", false},
		{"<23", "0", true},
		{"<23", "23.0", false},
	}
	for _, c := range cases {
		if got := mustRange(t, c.rng).Contains(mustVersion(t, c.version)); got != c.want {
			t.Errorf("%q contém %s = %v, quer %v", c.rng, c.version, got, c.want)
		}
	}
	for _, s := range []string{"0", "8.3", "999999999"} {
		if !(domain.Range{}).Contains(mustVersion(t, s)) {
			t.Errorf("a faixa zero recusou %s", s)
		}
	}
}

func TestNewRange(t *testing.T) {
	ok := []struct{ min, below string }{{"", ""}, {"7", ""}, {"", "9"}, {"7", "9"}, {"8.0", "8.0.1"}}
	for _, c := range ok {
		r, err := domain.NewRange(c.min, c.below)
		if err != nil {
			t.Errorf("NewRange(%q, %q) = %v", c.min, c.below, err)
			continue
		}
		if min, below := r.Bounds(); min != c.min || below != c.below {
			t.Errorf("Bounds() = %q, %q; quer %q, %q", min, below, c.min, c.below)
		}
	}
	bad := []struct{ min, below string }{
		{"9", "7"}, {"8", "8"}, {"8", "8.0"}, {"", "0"}, {"", "0.0"}, {"v8", ""}, {"", "x"}, {"^8", ""},
	}
	for _, c := range bad {
		if r, err := domain.NewRange(c.min, c.below); err == nil {
			t.Errorf("NewRange(%q, %q) = %q, quer erro", c.min, c.below, r)
		}
	}
}

func TestRangeIntersect(t *testing.T) {
	cases := []struct {
		a, b, want string
		ok         bool
	}{
		{"8", "8.3", ">=8.3 <8.4", true},
		{">=7", "<9", ">=7 <9", true},
		{">=7 <9", ">=8 <10", ">=8 <9", true},
		{"", "^8", ">=8 <9", true},
		{"", "", "", true},
		{">=7", ">=8", ">=8", true},
		{"<9", "<8", "<8", true},
		// Valores iguais escritos de formas diferentes: a ordem não muda nada.
		{">=8 <9.0", ">=8.0 <9", ">=8 <9", true},
		{"<8", ">=8", "", false},
		{"8.3", "8.4", "", false},
		{"<7", ">=8", "", false},
	}
	for _, c := range cases {
		a, b := mustRange(t, c.a), mustRange(t, c.b)
		for _, pair := range [][2]domain.Range{{a, b}, {b, a}} {
			got, ok := pair[0].Intersect(pair[1])
			if ok != c.ok || got.String() != c.want {
				t.Errorf("%q ∩ %q = %q, %v; quer %q, %v", pair[0], pair[1], got, ok, c.want, c.ok)
			}
		}
	}
}
