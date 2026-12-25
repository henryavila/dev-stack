package domain

// ExitFor calcula o código a partir dos estados dos itens (ADR 0006, item 12;
// D05-50 e D05-105). Em ordem: lista vazia sai ExitIncomplete, porque nada
// foi verificado; algum estado inválido, inclusive "", ou algum ItemUnverified
// sai ExitIncomplete; senão, algum ItemFail ou ItemAction sai ExitFail; senão,
// ExitOK. O erro de uso e a falha inesperada (D05-51) são decididos pelo cmd.
func ExitFor(states []ItemState) ExitCode {
	if len(states) == 0 {
		return ExitIncomplete
	}
	code := ExitOK
	for _, s := range states {
		switch {
		case !s.Valid(), s == ItemUnverified:
			return ExitIncomplete
		case s == ItemFail, s == ItemAction:
			code = ExitFail
		}
	}
	return code
}
