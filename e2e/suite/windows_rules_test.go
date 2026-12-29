//go:build e2e

package suite

import (
	"strings"
	"testing"
)

// deniedTry diz se a tentativa da conta comum foi negada mesmo. result é
// "<HRESULT> <identificador do erro>": o texto do erro muda com o idioma do
// Windows, e outro erro qualquer não prova que a porta está fechada. Na tarefa
// vale também "não encontrada": o Agendador esconde a que a conta não pode ler.
func deniedTry(name, result string) bool {
	number, id, _ := strings.Cut(result, " ")
	if number == "0x80070005" || number == "0x8013150A" { // do Windows, e a SecurityException do .NET
		return true
	}
	if !strings.HasPrefix(name, "tarefa") {
		return false
	}
	// O Register-ScheduledTask põe o número do Windows no identificador.
	return number == "0x80070002" ||
		id == "HRESULT 0x80070005,Register-ScheduledTask" || id == "HRESULT 0x80070002,Register-ScheduledTask"
}

func TestDeniedTry(t *testing.T) {
	for _, c := range []struct {
		name, result string
		want         bool
	}{
		{"listar a pasta", "0x80070005 UnauthorizedAccessException", true},
		{"gravar em HKLM", "0x8013150A SecurityException", true},
		{"listar a pasta", "0x80070002 FileNotFoundException", false},
		{"listar a pasta", "0x80131500 HRESULT 0x80070005,Register-ScheduledTask", false},
		{"listar a pasta", "passou", false},
		{"tarefa: parar", "passou", false},
		{"tarefa: parar", "0x80070005 UnauthorizedAccessException", true},
		{"tarefa: parar", "0x80070002 FileNotFoundException", true},
		{"tarefa: trocar", "0x80131500 HRESULT 0x80070005,Register-ScheduledTask", true},
		{"tarefa: trocar", "0x80131500 HRESULT 0x80070002,Register-ScheduledTask", true},
		{"tarefa: trocar", "0x80131500 HRESULT 0x80070057,Register-ScheduledTask", false},
		{"tarefa: trocar", "0x80131501 CommandNotFoundException", false},
		{"tarefa: desligar", "0x80131501 PropertyAssignmentException", false},
		{"tarefa: apagar", "", false},
	} {
		if got := deniedTry(c.name, c.result); got != c.want {
			t.Errorf("%s com %q: negado = %v, quer %v", c.name, c.result, got, c.want)
		}
	}
}

// hiveBlame diz de quem é a culpa do registro da pessoa que não descarregou com a
// tarefa rodando: da tarefa, se ele só saiu depois de ela parar.
func hiveBlame(freedWithoutTask bool) (defect bool, why string) {
	if freedWithoutTask {
		return true, "a tarefa prende o registro da pessoa: ele não descarregou em 60 s, e descarregou depois de ela parar"
	}
	return false, "o Windows não descarregou o registro dela em 60 s, nem em mais 60 s com a tarefa parada"
}

func TestHiveBlame(t *testing.T) {
	if defect, why := hiveBlame(true); !defect || why == "" {
		t.Errorf("solto só sem a tarefa: defeito = %v, %q; quer defeito", defect, why)
	}
	if defect, why := hiveBlame(false); defect || why == "" {
		t.Errorf("preso também sem a tarefa: defeito = %v, %q; quer não verificado, com o que foi visto", defect, why)
	}
}

// Desligada antes de parar, para o gatilho de cada minuto não a trazer de volta; o startTaskBody
// a liga.
const stopTaskBody = `
[void](Disable-ScheduledTask @task)
Stop-ScheduledTask @task
for ($i = 0; $i -lt 60 -and (Get-ScheduledTask @task).State -eq 'Running'; $i++) { [Threading.Thread]::Sleep(500) }
if ((Get-ScheduledTask @task).State -eq 'Running') { throw 'a tarefa nao parou' }
`

// blameHive para a tarefa para saber se é ela que segura o registro da pessoa, o
// que o sync.ps1 promete não fazer. Deixa a tarefa rodando.
func (p person) blameHive(t *testing.T) {
	t.Helper()
	win(t, winWait, "processos que a pessoa comum ainda tem", `
[ordered]@{ left = @(Get-Process -IncludeUserName | Where-Object { ([string]$_.UserName).EndsWith('\' + (Get-Data 'name')) } | ForEach-Object { $_.ProcessName }) }
`, p.data(), nil)
	winLater(t, winWait, "tarefa de pé", startTaskBody, nil)
	win(t, winWait, "parar a tarefa", stopTaskBody, nil, nil)
	defect, why := hiveBlame(p.waitHive(t, false))
	if defect {
		t.Error(why)
	} else {
		unproved(t, "a tarefa com a sessão da pessoa fechada", why)
	}
	win(t, winWait, "religar a tarefa", startTaskBody, nil, nil)
}
