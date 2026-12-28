package host

// ReadPorts são as portas que Observe recebe, em todos os comandos. A
// implementação de ReadFS, de ReadExec e de ReadPlatform posta aqui é de um
// tipo que não implementa FS, Exec nem Platform: a conversão para as portas de
// escrita falha (ADR 0003, item 6; D05-37).
type ReadPorts struct {
	FS       ReadFS
	Exec     ReadExec
	Platform ReadPlatform
	Clock    Clock
	Data     string // pasta de dados do usuário ($XDG_DATA_HOME/devstack); o cmd resolve
	Home     string // pasta pessoal; o cmd resolve
}

// Ports são as portas que Apply recebe.
type Ports struct {
	FS       FS
	Exec     Exec
	Platform Platform
	Clock    Clock
	Data     string // como em ReadPorts
	Home     string // como em ReadPorts
	Prompt   Prompt // só o Apply fala com a pessoa (ADR 0031, item 8)
}
