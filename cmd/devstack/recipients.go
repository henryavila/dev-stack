package main

import (
	"context"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
)

// recipientsCommands são os da lista de pessoas do cofre e das rotações, na tabela única.
func recipientsCommands() []command {
	const all = "recifra todo o cofre, ou nada; mostra a impressão da chave e pergunta o commit e o push"
	change := func(name domain.Command, help string, args ...string) command {
		return command{
			name: name, args: args, project: true, ports: true, vault: true, save: true, applies: true, other: true, secret: true,
			optional: name == domain.CommandVaultRecipientsReplace,
			help:     help + "; " + all,
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				in := app.VaultPeople{VaultSave: inv.save(), Name: inv.args[0], Identity: inv.other, PassFile: inv.passFile}
				if len(inv.args) > 1 {
					in.Key = inv.args[1]
				}
				app.VaultSetRecipients(ctx, inv.full(), name, in, emit)
			},
		}
	}
	return []command{
		{
			name: domain.CommandVaultRecipientsList, project: true, ports: true, vault: true,
			help: "lista quem abre o cofre, com a impressão da chave (a chave inteira só no --json); não usa a rede",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.VaultRecipients(ctx, inv.full(), inv.dir, emit)
			},
		},
		change(domain.CommandVaultRecipientsAdd, "põe uma pessoa na lista do cofre", "nome", "chave"),
		change(domain.CommandVaultRecipientsRemove, "tira uma pessoa e lista cada chave que ela podia ler, para trocar", "nome"),
		change(domain.CommandVaultRecipientsReplace, "troca a chave de uma pessoa, também a de recuperação; sem a chave, só recifra, para quando uma proposta antiga foi juntada", "nome", "chave"),
		{
			name: domain.CommandVaultRotated, args: []string{"id"}, many: true, project: true, ports: true, vault: true, save: true, applies: true,
			help: "marca como feita a rotação de cada id do vault status; o que termina em barra vale por prefixo",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.VaultRotated(ctx, inv.full(), inv.save(), inv.args, emit)
			},
		},
	}
}
