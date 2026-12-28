package tool

import (
	"archive/tar"
	"bytes"
	"strings"
	"testing"
)

func TestPacote(t *testing.T) {
	good := entry{name: member, body: exe}
	big := strings.Repeat("a", 5000)
	for name, c := range map[string]struct {
		entries []entry
		want    string // no erro; vazio é que o pacote serve
	}{
		"certo":                   {[]entry{{name: "mise/", kind: tar.TypeDir}, {name: "mise/LICENSE", body: "x"}, good, {name: "mise/z", body: "y"}}, ""},
		"sai da pasta":            {[]entry{good, {name: "mise/../../x", body: "x"}}, "sai da pasta"},
		"member por ..":           {[]entry{{name: "mise/x/../bin/mise", body: "x"}}, "sai da pasta"},
		"absoluto":                {[]entry{{name: "/mise/bin/mise", body: "x"}, good}, "sai da pasta"},
		"repetido":                {[]entry{good, {name: member, body: "outro"}}, "duas vezes"},
		"repetido de outro jeito": {[]entry{good, {name: "./mise/bin/mise", body: "outro"}}, "não é o arquivo"},
		"link simbólico":          {[]entry{{name: member, kind: tar.TypeSymlink, link: "/bin/sh"}}, "não é arquivo comum"},
		"link duro":               {[]entry{good, {name: "mise/x", kind: tar.TypeLink, link: member}}, "não é arquivo comum"},
		"fifo":                    {[]entry{good, {name: "mise/x", kind: tar.TypeFifo}}, "não é arquivo comum"},
		"pasta no lugar":          {[]entry{{name: member + "/", kind: tar.TypeDir}}, "não é o arquivo"},
		"vazio":                   {[]entry{{name: member}}, "não é o arquivo"},
		"sem o mise":              {[]entry{{name: "mise/bin/outro", body: "x"}}, "procurar mise/bin/mise"},
		"mise grande":             {[]entry{{name: member, body: strings.Repeat(big, 4)}}, "não é o arquivo"},
		"resto grande":            {[]entry{good, {name: "mise/x", body: big}, {name: "mise/y", body: big}, {name: "mise/z", body: big}}, "passa de 12000 bytes"},
	} {
		got, err := unpack(string(pack(t, c.entries...)), 12000)
		switch {
		case c.want != "":
			refused(t, err, c.want)
			if got != nil {
				t.Errorf("%s: devolveu %d bytes com o erro", name, len(got))
			}
		case err != nil || string(got) != exe:
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

// Pacote cortado ou estragado, também depois do mise, é erro.
func TestPacoteEstragado(t *testing.T) {
	whole := pack(t, entry{name: member, body: exe}, entry{name: "mise/z", body: strings.Repeat("z", 3000)})
	spoiled := bytes.Clone(whole)
	spoiled[len(spoiled)-8] ^= 1 // a soma do gzip
	for name, pkg := range map[string][]byte{
		"vazio": nil, "não é gzip": []byte("<html>"), "cortado": whole[:len(whole)-9], "soma": spoiled,
	} {
		if got, err := unpack(string(pkg), maxPlain); err == nil {
			t.Errorf("%s: aceitou, %q", name, got)
		}
	}
}
