package main

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

// newAP2b é o L-AP2b (ADR 0002, AP-2): ler ou mudar o ambiente do processo,
// inclusive pelas funções que o leem por dentro, em código que não é teste.
// cmd/devstack e internal/config leem o ambiente, menos as três de os/exec;
// internal/host/real é o único que resolve programa pelo PATH (ADR 0023,
// regra 6).
func newAP2b(c config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "ap2b",
		Doc:  "L-AP2b: leitura do ambiente fora de cmd e config (ADR 0002, AP-2)",
		Run: func(pass *analysis.Pass) (any, error) {
			rel := c.relDir(pass)
			env, path := envFuncs(), pathFuncs()
			readsEnv := underAny(rel, "cmd/devstack", "internal/config")
			resolves := underAny(rel, "internal/host/real")
			keyUses(pass, env, func(id *ast.Ident, key string) {
				if !readsEnv && !isTestPos(pass, id.Pos()) {
					report(pass, id.Pos(), "L-AP2b", "%s lê o ambiente; só cmd/devstack e internal/config o leem (AP-2)", key)
				}
			})
			keyUses(pass, path, func(id *ast.Ident, key string) {
				if !resolves && !isTestPos(pass, id.Pos()) {
					report(pass, id.Pos(), "L-AP2b", "%s resolve o programa pelo PATH; só internal/host/real o faz (ADR 0023, regra 6)", key)
				}
			})
			return nil, nil
		},
	}
}

func envFuncs() map[string]bool {
	return set("os.Getenv", "os.LookupEnv", "os.Environ", "os.ExpandEnv", "os.Setenv",
		"os.Unsetenv", "os.Clearenv", "syscall.Getenv", "syscall.Environ",
		"os.UserHomeDir", "os.UserConfigDir", "os.UserCacheDir", "os.TempDir")
}

func pathFuncs() map[string]bool {
	return set("os/exec.LookPath", "os/exec.Command", "os/exec.CommandContext")
}
