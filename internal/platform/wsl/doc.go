// Package wsl é o adaptador do WSL: o linux mais as partes do Windows
// (ADR 0029). Os scripts moram em scripts/ e entram no binário como
// constantes geradas em scripts_gen.go. Para gerar de novo, nesta pasta:
//
//	n=$(go test -run TestScriptsGerados -update) && printf '%s\n' "${n%%PASS*}" | gofmt > scripts_gen.go
//
// O read.ps1 faz toda a leitura numa chamada só, sem elevar, e vai por
// -EncodedCommand. O write.ps1 vai do mesmo jeito, com o read.ps1 colado depois:
// ele grava no registro da pessoa, pede administrador ou espera a tarefa, e a
// resposta é o Windows já mudado. O texto dele é fixo: os dados vão pela entrada
// padrão.
//
// O elevate.ps1 é uma linha só, sem comentário nem quebra no fim, porque vai
// como está na linha de comando elevada. Os valores entram depois dele, por
// posição e entre aspas simples: SID, SHA-256 do setup.ps1, modo, id, SHA-256 do
// sync.ps1 e SHA-256 da CA (ou vazio). Os bytes dos três ficam no registro da
// pessoa; nenhum script abre arquivo dela.
//
// O keep.sh roda como root na distro: guarda o bloco do /etc/hosts, o restore.sh
// e a devstack-hosts.service, que repõe o bloco depois que o WSL refaz o arquivo.
package wsl
