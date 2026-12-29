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
   **Mecanismo da máscara** (decidido pelo operador em 2026-12-15, D05-39):
   - `Secret` implementa `fmt.Formatter` e `slog.LogValuer`, e os dois devolvem uma máscara fixa;
   - `MarshalJSON` e `MarshalText` falham;
   - o valor só sai por um método de nome único, usado nos pontos de entrega e vigiado pelo analisador do item 5.
   - **O método é `Reveal()`** (decidido pelo operador em 2026-12-15, D05-97, nome do método do `Secret`). **Implementado no D06** (`internal/domain/secret.go`, assinatura do [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md)): `NewSecret` guarda uma cópia, `Reveal` devolve outra cópia em `[]byte`, `Format` e `LogValue` dão a máscara fixa `[segredo]` em todo verbo que chega ao `Format`, com qualquer largura e flag (o `%T` e o `%p` o `fmt` resolve antes, com o tipo e um endereço, sem o valor), e `MarshalJSON` e `MarshalText` sempre falham (o `MarshalText` cobre também `encoding/xml` e o `Secret` como chave de mapa em JSON). O `encoding/gob` não chama `MarshalText`: ele recusa o `Secret` porque o tipo não tem campo exportado. O valor só vive num closure, atrás de um ponteiro: num campo não exportado, onde o `fmt` não chama o `Format`, ele sai como endereço em todo verbo; um percorredor por reflexão chega à função e não aos bytes, e o `reflect.DeepEqual` de dois `Secret` criados por `NewSecret` com o mesmo valor é falso; como o `==`, o `DeepEqual` compara por identidade e não diz nada sobre o valor. A comparação com `==` é por identidade: não diz "mesmo segredo" nem "vazio".
4. O valor chega ao cliente (mysql, psql e outros) **por stdin ou por arquivo 0600**, nunca por argv. Argv é legível por qualquer usuário no `/proc` e aparece em `ps`.
5. Um lint proíbe formatar segredo. **Ferramenta e cartão** (decidido pelo operador em 2026-12-15, D05-27): um analisador próprio, não o `forbidigo`. Ele recusa `Secret` como argumento de `fmt`, `log`, `slog` e `errors` e vigia o método de nome único do item 3. Entra num cartão de gate próprio, com fixtures negativas, na mesma leva do D06, junto com os outros lints do D01 ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)). A biblioteca e o lugar do analisador ficam no ADR 0024 (D05-96, [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md)).
   - **Onde o `Reveal()` é permitido** (decidido pelo operador em 2026-12-15, D05-98, o que o analisador vigia): a chamada de `Reveal()` só é aceita nos pacotes de uma lista, vazia no D06, porque ainda não há ponto de entrega; fora dela, é achado. O resultado de `Reveal()` nunca vai direto a `fmt`, `log`, `slog` ou `errors`.
   - **Também nos logs de teste** (decidido pelo operador em 2026-12-15, D05-98): nem o `Secret` nem o resultado de `Reveal()` vão a `t.Log`, `t.Error`, `t.Fatal` e afins do `testing`. Os logs da CI de um repositório público são públicos.
   - **Implementado** no cartão de lints do D06: o L-SEC do `gatelint` ([ADR 0024](0024-analisador-proprio-do-gate.md)). Recusa (a) valor cujo tipo contém `Secret`, em qualquer profundidade, como argumento de `fmt`, `log`, `log/slog`, `errors`, dos métodos de log do `testing` (inclusive `t.Attr` e o nome do `t.Run`) e de `print`, `println` e `panic`; (b) o resultado de `Reveal()`, direto ou convertido, nesses destinos, em todo `Write` ou `WriteString` e em `io.WriteString`; (c) todo uso de `Reveal` (chamada, valor de método, expressão de método, chamada por interface) fora da lista e do pacote que declara o tipo. A lista fica no código do `gatelint` (`defaultConfig`), vazia no D06; nos pacotes dela, só a escrita por `Write`, `WriteString` e `io.WriteString` fica liberada. Os testes de `internal/domain` ficam fora do (a) e do (b), para provar a máscara. Sem o tipo `Secret` com o método `Reveal`, o `gatelint` sai 2.
   - **A lista desde o M2-01:** `internal/seal` e `internal/provider/vault` ([ADR 0031](0031-cofre.md), item 1), por pacote exato: o subpacote deles fica fora. O `TestSecProductList` do `gatelint` prova os dois aceitos e `provider`, outro provider, `app`, `cmd/devstack` e um subpacote do `seal` recusados.
   - **O que deixa passar:** nenhum fluxo de dado é seguido: um segredo copiado para um `[]byte` e depois formatado passa no (b), e a defesa é a lista do (c), que mostra quem lê segredo, e a revisão. O (a) não vê o `Secret` atrás de uma interface (`any` que guarda um `Secret`, inclusive no `panic(any(s))` e no `t.Output()` passado adiante como `io.Writer`) nem um destino de fora da lista (outra biblioteca de log, o `Write` de quem recebe o `Secret` inteiro por outro método). O (c) só olha o método `Reveal`; um método de outro nome que devolva o valor seria furo do tipo, e o teste de reflexão do `Secret` recusa método exportado fora da lista deste ADR.
6. **Cofre:**
   - o devstack nunca imprime valor fora do editor;
   - o `vault status` compara HMAC com chave, nunca o texto puro;
   - o drift local mostra a diferença por chave, sem valores;
   - o texto puro do `capture` fica numa pasta 0700;
   - o destino do `apply` é 0600 por padrão.
7. **Rotação no banco:** quando a senha do `.env` diverge, a ação `rewrite` (ADR [0003](0003-efeitos-executor-so-leitura-e-sandbox.md)) roda o `ALTER USER` com o `Secret` por stdin.
8. A CA local e as chaves privadas (SSH, gpg, credenciais do Claude, tokens OAuth) nunca entram no cofre e, por isso, nunca viram `Secret` de cofre.

**Implementado no D06:** o tipo `Secret` (`internal/domain/secret.go`) e, no cartão de lints da mesma leva, o analisador (L-SEC do `gatelint`, item 5), que roda sobre esse tipo nos passos "gatelint" do gate.

**Decisões de 2026-12-22**

- **Segredo em env e em argv** (decidido pelo operador em 2026-12-22, D05-83): proibido também em variável de ambiente, que outro processo do mesmo usuário lê no `/proc`. O hook que precisa de um segredo o recebe por stdin ou por arquivo 0600; o cliente que só lê env usa o arquivo de opções dele (`--defaults-extra-file`, `.pgpass`). **Ainda não implementado (M2).**
- **Segredo na memória** (decidido pelo operador em 2026-12-22, D05-84): o devstack não promete zerar o valor depois do uso, porque o Go não garante que nenhuma cópia fica.

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Lint que proíbe formatar `Secret` (também em `t.Log` e afins) e aceita `Reveal()` só nos pacotes da lista | L-SEC do `gatelint`, nos passos "gatelint" do gate; testes com fixture que viola (1), que cumpre (0) e que quebra (2), lista vazia e lista com um pacote, e desligar cada parte (a), (b) e (c) derruba o teste | existe (cartão de lints do D06), sobre o `Secret` de `internal/domain` |
| `Secret` mascarado em `fmt` e `slog`; `MarshalJSON` e `MarshalText` falham | teste unitário do tipo (`internal/domain/secret_test.go`): valor sentinela ausente de `fmt` (verbos, largura e flags, ponteiro, `any`, slice, mapa, campo exportado e não exportado), erros, `log`, `slog` (texto e JSON), `json`, `xml`, `gob` (recusa por falta de campo exportado), `text/template` e um percorredor por reflexão; `reflect.DeepEqual` não compara o valor; máscara igual para vazio, curto e longo; métodos exportados exatamente `Reveal`, `Format`, `LogValue`, `MarshalJSON` e `MarshalText`, por reflexão; `Reveal` devolve cópia, e slice vazio não nil no valor zero | existe (D06, D05-39, D05-97) |
| Nenhum valor em stdout, stderr, log ou JSON | caso `cofre_aplica` do e2e: numa máquina nova, o `install` recria o `.env` do cofre byte a byte, e o valor não aparece na saída com e sem `--json`, no estado do devstack nem no journal do sistema; casos `cofre_ida_e_volta`, `cofre_captura`, `cofre_remove_pessoa` e `cofre_recuperacao`: o valor não aparece na saída com `--json` dos verbos do `vault`, na do `vault list` em texto, no journal, nos objetos git dos clones nem em arquivo fora do destino, da cópia do `--force` e do que o próprio teste gravou | existe (M2-09A e M2-09B) |
| Senha rotacionada pelo fluxo faz o serviço recusar o valor antigo | A10 parte 2 | M3 |
| Nada de segredo em argv | revisão de outra família; teste de contrato do provider `service` contra o real | D31 |

## Consequências

- Vazar um segredo pede um gesto explícito no código: chamar `Reveal()`, que o analisador só aceita nos pacotes da lista (D05-98) e que a revisão enxerga.
- Todo ponto de entrega novo (cliente do banco, `apply` do cofre) põe o seu pacote na lista do analisador, e a lista mostra quem lê segredo.
- Um `Secret` dentro de uma struct serializada em JSON faz a serialização falhar, em vez de vazar o valor.
- Há um analisador próprio a manter.
- Todo ponto que entrega segredo a um processo precisa de stdin ou de arquivo temporário 0600, o que pede cuidado com limpeza do arquivo e com clientes que só aceitam a senha por argv ou por env.
- Depurar fica mais difícil: o valor nunca aparece, nem no modo verboso.
- O tipo protege o processo do devstack. Ele não protege o segredo depois que chegou ao cliente nem o arquivo de destino do `apply`, que ficam com as permissões e o `.gitignore`.

## Alternativas descartadas

- **Segredo como `string` com cuidado nos logs.** É o que o motor antigo fazia, e vazou.
- **`String()` que devolve a máscara.** Com `String()`, o tipo vira texto em qualquer `+` ou `fmt` sem ninguém notar, e um `String()` trocado por engano devolve o valor. O escopo pede o tipo sem `String()`.
- **Campo não exportado sem nenhum método de formatação, contando só com o lint** (D05-39): `fmt.Sprintf("%v", s)` imprime o conteúdo do campo.
- **`forbidigo` como lint de segredo** (D05-27): casa por nome, não por tipo, e deixa passar.
- **Senha por argv com `ps` "protegido".** Depende da configuração do host (`hidepid`), que o devstack não controla.
- **`Reveal()` livre em qualquer pacote, vigiando só o destino** (D05-98): um ponto de entrega novo apareceria sem passar pela lista, e um destino que o analisador não conhece vazaria.
- **Deixar `t.Log` e afins fora do analisador** (D05-98): um teste que falha imprimiria o segredo no log público da CI.

## Em aberto

Nenhum item.
