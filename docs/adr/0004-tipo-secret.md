# 0004. Tipo `Secret`

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Regras de código, "`Secret` é um tipo"; Cofre; M3, D31; Provas A4 e A10; decisões do operador: n.º 4, 5, 20 e 23)

## Contexto

O devstack manipula segredos o tempo todo: o `.env` inteiro do App-A vem do cofre (decisão 23), as senhas de banco são criadas e rotacionadas a partir dele (D31, A10), e o cofre do time e o pessoal são abertos pela identidade age de cada pessoa (decisões 4 e 5).

No motor antigo (`machine/` do App-A), segredo era string. Os hooks eram carregados por `source` e herdavam o `set -x` de quem chamava, e senhas vazaram no trace: foram 9 rodadas de revisão até um guarda de xtrace compartilhado (AP-1). Os helpers de senha e SQL foram escritos três vezes (mysql, postgres, redis), e o mesmo vazamento foi corrigido três vezes (AP-4). Disciplina não bastou: a garantia precisa vir do compilador.

## Decisão

1. `Secret` é um tipo de `internal/domain`. Todo segredo que o devstack manipula (valor do cofre, senha de banco, chave de `.env` vinda do cofre) é um `Secret`.
2. `Secret` **não tem `String()`**. O valor não vira texto por conversão implícita.
3. Em log e em erro, `Secret` aparece mascarado. O valor nunca chega a stdout, stderr, log, mensagem de erro ou saída `--json` (ADR [0006](0006-saida-schema-1-e-codigos-de-saida.md)).
4. O valor chega ao cliente (mysql, psql e outros) **por stdin ou por arquivo 0600**, nunca por argv. Argv é legível por qualquer usuário no `/proc` e aparece em `ps`.
5. Um lint proíbe formatar segredo.
6. **Cofre:**
   - o devstack nunca imprime valor fora do editor;
   - o `vault status` compara HMAC com chave, nunca o texto puro;
   - o drift local mostra a diferença por chave, sem valores;
   - o texto puro do `capture` fica numa pasta 0700;
   - o destino do `apply` é 0600 por padrão.
7. **Rotação no banco:** quando a senha do `.env` diverge, a ação `rewrite` (ADR [0003](0003-efeitos-executor-so-leitura-e-sandbox.md)) roda o `ALTER USER` com o `Secret` por stdin.
8. A CA local e as chaves privadas (SSH, gpg, credenciais do Claude, tokens OAuth) nunca entram no cofre e, por isso, nunca viram `Secret` de cofre.

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Lint que proíbe formatar `Secret` | lint de segredo do gate | não existe; ver "Em aberto" |
| `Secret` mascarado em log, erro e JSON | teste unitário do tipo | D06, junto do tipo |
| Nenhum valor em stdout, stderr, log ou JSON | A4 (`vault capture` + `vault apply` recriam o `.env` byte a byte) | M2 |
| Senha rotacionada pelo fluxo faz o serviço recusar o valor antigo | A10 parte 2 | M3 |
| Nada de segredo em argv | revisão de outra família; teste de contrato do provider `service` contra o real | D31 |

## Consequências

- Vazar um segredo pede um gesto explícito no código, que o lint e a revisão enxergam.
- Todo ponto que entrega segredo a um processo precisa de stdin ou de arquivo temporário 0600, o que pede cuidado com limpeza do arquivo e com clientes que só aceitam a senha por argv ou por env.
- Depurar fica mais difícil: o valor nunca aparece, nem no modo verboso.
- O tipo protege o processo do devstack. Ele não protege o segredo depois que chegou ao cliente nem o arquivo de destino do `apply`, que ficam com as permissões e o `.gitignore`.

## Alternativas descartadas

- **Segredo como `string` com cuidado nos logs.** É o que o motor antigo fazia, e vazou.
- **`String()` que devolve a máscara.** Com `String()`, o tipo vira texto em qualquer `+` ou `fmt` sem ninguém notar, e um `String()` trocado por engano devolve o valor. O escopo pede o tipo sem `String()`.
- **Senha por argv com `ps` "protegido".** Depende da configuração do host (`hidepid`), que o devstack não controla.

## Em aberto

1. **Mecanismo da máscara sem `String()`.** O escopo diz "sem `String()`" e "mascarado em log e erro", mas não como. Opções: (a) implementar `fmt.Formatter` e `slog.LogValuer` devolvendo uma máscara fixa, e `MarshalJSON`/`MarshalText` falhando; (b) campo não exportado sem nenhum método de formatação, contando só com o lint. Recomendação: (a), com o valor acessível só por um método de nome único usado nos pontos de entrega. Risco de (b): `fmt.Sprintf("%v", s)` imprime o conteúdo do campo.
2. **Segredo por variável de ambiente.** O ADR [0005](0005-hooks-como-processo.md) dá aos hooks entrada por env ou JSON, e alguns clientes só aceitam senha por env (`MYSQL_PWD`, `PGPASSWORD`). O ambiente é legível pelo mesmo usuário no `/proc`. Recomendação: proibir `Secret` em env e em argv; hook que precisa de segredo o recebe por stdin ou por arquivo 0600. Custo: clientes que só leem env pedem arquivo de opções (`--defaults-extra-file`, `.pgpass`).
3. **Ferramenta e cartão do lint.** O escopo põe o lint de segredo no D01, que fechou sem ele porque ainda não havia Go. Opções: `forbidigo` do golangci-lint ou um analisador próprio. Recomendação: analisador próprio que recusa `Secret` como argumento de `fmt`, `log`, `slog` e `errors`, entregue com o D06. Custo: um analisador a manter. Risco do `forbidigo`: casa por nome, não por tipo, e deixa passar.
4. **Valor do segredo na memória.** O escopo não fala de zerar o buffer depois do uso. Recomendação: não prometer; o Go não garante que a cópia some, e prometer seria falso.
