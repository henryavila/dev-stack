package site

import (
	"fmt"
	"strings"
)

// confFor escreve o .conf do template static (ADR 0028, item 3). É pura: o mesmo
// pedido dá sempre o mesmo texto, e o Observe o compara inteiro. cert e key são
// os lugares que a plataforma deu.
func confFor(a ask, cert, key string) ([]byte, error) {
	names := strings.Join(a.names, " ")
	root, err := quote(a.root)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString("# Gerado pelo devstack: a mudança feita aqui à mão é desfeita.\n")
	if a.https == httpsRedirect {
		fmt.Fprintf(&b, "server {\n%s    server_name %s;\n    return 301 https://$host$request_uri;\n}\n", listen80, names)
	}
	b.WriteString("server {\n")
	if a.https != httpsRedirect {
		b.WriteString(listen80)
	}
	if a.tls() {
		b.WriteString(listen443)
	}
	fmt.Fprintf(&b, "    server_name %s;\n", names)
	if a.tls() {
		certArg, err := quote(cert)
		if err != nil {
			return nil, fmt.Errorf("o lugar do certificado: %w", err)
		}
		keyArg, err := quote(key)
		if err != nil {
			return nil, fmt.Errorf("o lugar da chave: %w", err)
		}
		fmt.Fprintf(&b, "    ssl_certificate %s;\n    ssl_certificate_key %s;\n", certArg, keyArg)
	}
	fmt.Fprintf(&b, "    root %s;\n%s}\n", root, static)
	return []byte(b.String()), nil
}

const (
	// A escuta é só na própria máquina: o arquivo de hosts aponta para 127.0.0.1,
	// e a rede não tem por que alcançar um projeto em desenvolvimento.
	listen80  = "    listen 127.0.0.1:80;\n"
	listen443 = "    listen 127.0.0.1:443 ssl;\n    http2 on;\n"

	static = `    index index.html;
    location / {
        try_files $uri $uri/ =404;
    }
    location ~ /\. {
        deny all;
    }
`
)

// quote é o único jeito de um caminho entrar no .conf: confere de novo, e o que
// passa não precisa de escape.
func quote(name string) (string, error) {
	if err := checkPath(name); err != nil {
		return "", err
	}
	return `"` + name + `"`, nil
}
