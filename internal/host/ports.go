package host

// ReadPorts são as portas que Observe recebe, em todos os comandos. A
// implementação de ReadFS e de ReadExec posta aqui é de um tipo que não
// implementa FS nem Exec: a conversão para as portas de escrita falha
// (ADR 0003, item 6; D05-37).
type ReadPorts struct {
	FS   ReadFS
	Exec ReadExec
}

// Ports são as portas que Apply recebe.
type Ports struct {
	FS   FS
	Exec Exec
}
