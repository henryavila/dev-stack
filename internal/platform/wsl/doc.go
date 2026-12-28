// Package wsl é o adaptador do WSL: o linux mais as partes do Windows
// (ADR 0029). Por ora só traz os scripts do Windows, que moram em scripts/ e
// entram no binário como constantes geradas em scripts_gen.go. Para gerar de
// novo, nesta pasta:
//
//	n=$(go test -run TestScriptsGerados -update) && printf '%s\n' "${n%%PASS*}" | gofmt > scripts_gen.go
package wsl
