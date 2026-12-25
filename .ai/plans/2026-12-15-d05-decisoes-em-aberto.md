# Decisões em aberto do D05 (2026-12-15)

Os ADRs 0001–0021 estão propostos. Cada um só é aceito quando os itens dele forem decididos. Este arquivo junta os itens, agrupados pelo momento em que bloqueiam.

O ADR 0022 já foi aceito e não tem itens em aberto. Um item que aparece em mais de um ADR entra uma vez só, com todos os ADRs na coluna ADR. Os D05-96 a 106 não vieram dos ADRs: são pontos do plano da leva do D06 (N2 a N14), numerados aqui quando o operador os decidiu.

## Para decidir primeiro

Os 8 itens prioritários (D05-01, 04, 05, 06, 16, 27, 28 e 39) foram decididos pelo operador em 2026-12-15. Na mesma data, à tarde, ele decidiu o D05-82 e, em lote pela recomendação, os D05-08, 10, 11, 12, 15, 18, 20, 21, 22, 24, 25 e 26. Todos estão em "Decididos".

À noite, ele decidiu pela recomendação os 15 de "Antes de ligar o ruleset": D05-02, 03, 07, 09, 13, 14, 17, 19 e 23 e os achados novos D05-90 a D05-95. Nos D05-19 e D05-23, a recomendação foi revista antes da pergunta: a imagem fixada é a `ubuntu-26.04`, não a `ubuntu-24.04` que o ADR recomendava, e as subpastas seguem uma lista de entradas, porque a regra antiga reprovaria o `verify-sondas.sh` da L3A. Nenhum item bloqueia mais o ruleset.

Ainda à noite, para o D06, ele decidiu pela recomendação os 14 de "Antes do D06" (D05-29 a 38 e 40 a 43) e nove de "Antes do M1" (D05-49, 50, 51, 61, 65, 66, 67, 68 e 73). No D05-33, em que os ADRs divergiam, vale a posição do ADR 0015 (limite aceito até existir código gerado), e o ADR 0002 se alinha a ela. Na mesma conversa, ele decidiu onze pontos do plano do D06 que não tinham número; eles entram aqui como D05-96 a 106, já decididos. Os pontos de processo da leva estão em "Processo do D06". Os próximos a decidir são os de "Antes do M1".

## Decididos

Em todos, o operador escolheu a recomendação. Cada decisão está registrada na seção "Decisão" do ADR, com a marca "(decidido pelo operador em 2026-12-15, D05-NN)". A coluna Implementação diz onde ela está:
- **Implementado na leva 3:** D05-04 e 05 (cartão L3B), 06 (L3C), 16 (L3A), 28 (L3D) e 82 (L3E), na `main` com a CI verde. A prova real da sonda do D05-16 continua com o operador, na distro, e pede antes o modo do D05-91.
- **Só texto:** D05-08, 09, 10, 11, 12, 14, 15, 17 e 25. O ADR e, quando era o caso, o escopo (`2026-12-14-devstack-escopo.md`) já dizem o decidido; não há código a fazer.
- **Texto já escrito:** D05-92 e 93, no ADR 0018 e no `docs/signing.md`. O D05-93 pede ao operador uma conferência antes do primeiro `allowed_signers`.
- **Campo do ruleset:** D05-02 e 03 entram no passo a passo do D05-01; o ADR já diz o decidido. Os comentários do D05-02 no `governance.yml` e no `check-governance.sh` já dizem o decidido.
- **Leva 4 (feita):** D05-07, 13, 18, 19, 20, 21, 22, 23, 24, 26, 90, 91, 94 e 95, nos cartões L4A a L4D (seção abaixo). Do D05-22 falta só a parte do catálogo, que entra com o primeiro hook.
- **Outros cartões:** D05-01 (operador, depois da sonda), 27 (lints com o D06) e 39 (D06). O ADR de cada um diz o que ainda não foi feito.
- **Só texto, do D06:** D05-31, 33, 41 e 103. O D05-31 já valia no `.golangci.yml`; a tabela do escopo passou a citar `domain` na linha de `app`.
- **D06:** D05-29, 30, 32, 34 a 38, 40, 42, 43, 49, 50, 51, 68, 97 a 102, 104, 105 e 106. O ADR diz "Ainda não implementado (D06)", e a coluna Implementação diz o cartão do rascunho do D06 que o faz. O D05-96 pede antes o ADR 0024.
- **Depois do D06:** D05-61, 66, 67 e 73 (D12, com o `state` e a trava) e 65 (D14, com o adaptador `wsl`).

| # | ADR | Decisão do operador | Implementação |
|---|---|---|---|
| D05-01 | [0017](../../docs/adr/0017-governanca-protegida.md) | O orquestrador prepara um passo a passo para o operador: commit do `.github/allowed_signers` com a chave principal e a de reserva, e ruleset da `main` com os checks `governance-verifier`, `terms-verifier` e `gate` obrigatórios, só merge commit e origem dos checks fixada no app do GitHub Actions. Quem liga é o operador, só depois que a sonda do D05-16 passar. | operador, depois da sonda |
| D05-02 | [0017](../../docs/adr/0017-governanca-protegida.md) | O ruleset exige branch atualizada antes do merge; a fila de merge fica descartada. No `merge_group`, o workflow vem do commit da fila, que inclui o PR, e o `governance.yml` não lê esse evento. | campo do ruleset no passo a passo do D05-01 (ADR 0017); os comentários do `governance.yml` e do `check-governance.sh` mudam com o D05-19 |
| D05-03 | [0016](../../docs/adr/0016-termos-proibidos.md), [0017](../../docs/adr/0017-governanca-protegida.md) | O ruleset exige PR para a `main`, sem bypass. Quando ele ligar, as levas fecham por PR, com a aprovação assinada, e não mais por push direto. | campo do ruleset no passo a passo do D05-01 (ADRs 0016 e 0017) |
| D05-04 | [0016](../../docs/adr/0016-termos-proibidos.md) | O `terms-verifier` confere a árvore de cada commit de `base..head` do PR, não só a do head. | implementado, cartão L3B (ADR 0016) |
| D05-05 | [0016](../../docs/adr/0016-termos-proibidos.md) | O `pre-push` e o `terms-verifier` conferem também a mensagem de commit, a mensagem de tag anotada e o nome da ref, com a mesma saída sem termo. | implementado, cartão L3B (ADR 0016) |
| D05-06 | [0017](../../docs/adr/0017-governanca-protegida.md) | A pasta `.ai/memory/` inteira vira caminho de governança. | implementado, cartão L3C (ADR 0017) |
| D05-07 | [0017](../../docs/adr/0017-governanca-protegida.md) | Lista de `# shellcheck disable=` permitidos sem ADR, em `scripts/governance/`, com motivo na mesma linha, só com o `SC2329`. | implementado, cartão L4B (ADR 0017) |
| D05-08 | [0017](../../docs/adr/0017-governanca-protegida.md) | Os falsos positivos do R4 (`needs: [` em várias linhas e `name:` com `\` em aspas duplas) ficam aceitos; o autor reescreve a linha. | só texto (ADR 0017) |
| D05-09 | [0017](../../docs/adr/0017-governanca-protegida.md) | Só a assinatura: o head de aprovação não precisa ser vazio. | só texto (ADR 0017) |
| D05-10 | [0017](../../docs/adr/0017-governanca-protegida.md) | Vale o código: o R4 reserva os dois nomes de check, `governance-verifier` e `terms-verifier`; o escopo passa a dizer "os nomes". | só texto (ADR 0017 e escopo) |
| D05-11 | [0017](../../docs/adr/0017-governanca-protegida.md) | Vale o código: `scripts/` inteira e os arquivos e pastas de agente em qualquer pasta são governança; o escopo passa a citá-los, com a `.ai/memory/` da D05-06. | só texto (ADR 0017 e escopo) |
| D05-12 | [0017](../../docs/adr/0017-governanca-protegida.md) | Vale o código: o R5 pega `go.mod` e `go.work` em qualquer pasta e `.go` novo fora de `internal/` e `cmd/`; o escopo passa a citá-los. | só texto (ADR 0017 e escopo) |
| D05-13 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Guardar no `.versions` e conferir a cada assinatura o SHA-256 do `ssh-keygen.exe` instalado. | implementado, cartão L4D (ADR 0018) |
| D05-14 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Trocar a versão do OpenSSH basta o `.versions`, sem ADR novo. | só texto (ADR 0018) |
| D05-15 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Vale o código e o doc: a aprovação usa `git commit-tree -S`; o escopo passa a citá-lo no lugar de `commit -S --allow-empty`. | só texto (ADR 0018 e escopo) |
| D05-16 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Antes do ruleset, uma sonda no `verify.sh` tenta alcançar o servidor 9P do Windows pelo vsock e falha se conectar. Se conectar de verdade, o desenho da distro muda (por exemplo, outra VM) num ADR novo. | implementado, cartão L3A (ADR 0019); prova real com o operador |
| D05-17 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Os cinco itens não provados da distro (leitura direta, rede local, NAT, OSC 52 e primeira abertura do Ubuntu) ficam como limite aceito. | só texto (ADR 0019) |
| D05-18 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | O `verify.sh` procura o `wsl.exe` e o `cmd.exe` na união do `PATH` de quem chamou com os diretórios fixos do sistema; `PATH` vazio conta como só os fixos. | implementado, cartão L4A (ADR 0019) |
| D05-19 | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | O `ci.yml` fixa `ubuntu-26.04`, e o `governance.yml` sobe para `ubuntu-26.04` junto, para os dois ficarem iguais. A CI ficou verde na 26.04 em 2026-12-15. | implementado, cartão L4C (ADR 0014) |
| D05-20 | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | O `tools.sh` valida a declaração inteira logo depois de ler o arquivo, antes de criar pasta ou baixar. | implementado, cartão L4C (ADR 0014) |
| D05-21 | [0015](../../docs/adr/0015-limites-e-cobertura.md) | O `check-limits.sh` mede só o tamanho dos `.awk` do gate (≤ 400 linhas). | implementado, cartão L4C (ADR 0015) |
| D05-22 | [0005](../../docs/adr/0005-hooks-como-processo.md), [0015](../../docs/adr/0015-limites-e-cobertura.md) | 0015: o `check-limits.sh` mede o shell sem `.sh` pelo mesmo critério de shebang do shellcheck. 0005: em `catalog/` e `packs/`, o hook usa `.sh` minúsculo, conferido quando o primeiro hook entrar. | implementado, cartão L4C (ADRs 0005 e 0015), menos a parte do catálogo, que entra com o primeiro hook |
| D05-23 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | O `modes_test.sh` confere as subpastas com lista de entradas: `create`, `setup`, `verify` e `vsock-probe` em 100755; o resto das subpastas (inclusive `terms/` e `gate/`) em 100644. | implementado, cartão L4C (ADR 0021) |
| D05-24 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | O gate recusa `*_test.sh` em subpasta de `scripts/`. | implementado, cartão L4C (ADR 0021) |
| D05-25 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | Os dois nomes atuais das bibliotecas de teste das subpastas ficam aceitos. | só texto (ADR 0021) |
| D05-26 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | O `check-governance.sh` confere as bibliotecas antes do `source` e sai 2 sem elas. | implementado, cartão L4B (ADR 0021) |
| D05-27 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md), [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md), [0004](../../docs/adr/0004-tipo-secret.md), [0008](../../docs/adr/0008-estado-do-host.md), [0009](../../docs/adr/0009-contrato-de-plataforma.md), [0012](../../docs/adr/0012-estrategia-de-testes.md), [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | Os lints do D01 que faltam (AP-2, AP-5, AP-14, motor atrás de `tee`, plataforma, caminho absoluto, segredo, assert de texto, sem `eval`, sem `grep -q` em pipe, sem caminho de outro repositório) entram num cartão de gate próprio, com fixtures negativas, na mesma leva do D06. Plataforma e caminho absoluto ficam proibidos fora de `internal/platform/`. O segredo é vigiado por um analisador próprio, não pelo `forbidigo`. | cartão de lints com o D06 |
| D05-28 | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md), [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | A árvore de `internal/` fica fechada: cada linha do `scripts/gate-packages.txt` vira pacote exato, e a lista nomeia os dez providers, os três adaptadores e `ui/cli`. Subpacote novo pede ADR e uma linha na lista. | implementado, cartão L3D (ADRs 0001, 0002 e 0014) |
| D05-29 | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md) | Uma regra do `depguard` nega a `plan`, `resolve` e `domain` a biblioteca padrão com IO, com fixture no `scripts/depguard_test.sh`. | D06, cartão de lints (ADR 0001) |
| D05-30 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | A tabela de teto por pacote (14.200 linhas e 800 de reserva) vale, conferida pelo `check-limits.sh` e revista por ADR no fim do M1. | D06, cartão de lints (ADR 0002) |
| D05-31 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | `app` importa `domain`; a linha de `app` no ADR e no escopo cita `domain`. | só texto (ADR 0002 e escopo); o `.golangci.yml` já permitia |
| D05-32 | [0015](../../docs/adr/0015-limites-e-cobertura.md) | O `check-limits` acusa o `.go` com o cabeçalho de gerado fora da primeira linha útil. | D06, cartão de lints (`measure.awk` e um teste; ADR 0015) |
| D05-33 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md), [0015](../../docs/adr/0015-limites-e-cobertura.md) | Vale a posição do 0015: o cabeçalho de gerado forjado fica como limite aceito até existir código gerado, com a recusa na governança (0017); o 0002 se alinha. | só texto (ADRs 0002 e 0015) |
| D05-34 | [0020](../../docs/adr/0020-nao-objetivos-e-sinais.md) | O sinal do não-objetivo "Linux nativo e Mac" são os lints de plataforma e de caminho absoluto do ADR 0009; o `docs/SPEC.md` os cita quando existirem. | D06, cartão de lints (ADR 0020; o SPEC muda com os lints) |
| D05-35 | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md) | O harness de contrato do `testkit` compara os providers registrados com os tipos de `domain` e falha na diferença. | D06, cartão do `testkit` (ADR 0001) |
| D05-36 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) | Cada provider declara os comandos de observação numa lista de programas e prefixos de argumentos, entregue no construtor do `Exec` só leitura. | D06, cartão das portas (ADR 0003) |
| D05-37 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) | O `Observe` recebe só portas de leitura em todos os comandos, também no `install`. | D06, cartão das portas (ADR 0003) |
| D05-38 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) | O valor zero de `Effect` é inválido, e o executor recusa a `Action` com ele, com teste no D06. | D06, cartão de `domain` (ADR 0003) |
| D05-39 | [0004](../../docs/adr/0004-tipo-secret.md) | O `Secret` implementa `fmt.Formatter` e `slog.LogValuer` com máscara fixa; `MarshalJSON` e `MarshalText` falham; o valor só sai por um método de nome único, que o analisador do D05-27 vigia. | D06 (Secret) |
| D05-40 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Envelope: obrigatórios `schema`, `exit` e `items`; no item, `id` e `state`; `command` no lugar de `script`; `scope` sai. | D06, cartão da saída (ADR 0006) |
| D05-41 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | O schema 1 do devstack é definição nova, que reaproveita o número. | só texto (ADR 0006) |
| D05-42 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | JSON Schema da saída gerado das structs de `ui/cli`, publicado em `docs/` e conferido na CI. | D06, cartão da saída (ADR 0006) |
| D05-43 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | `devstack version --json` entra na API estável, com o schema 1. | D06, cartão do `cmd` (ADR 0011) |
| D05-49 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | `unverified` é o `state` do "não verificado", junto de `ok`, `fail`, `warn`, `skip` e `action`. | D06, cartões de `domain` e da saída (ADR 0006) |
| D05-50 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | `exit` é 2 se algum item é `unverified`; senão 1 se algum é `fail` ou `action`; senão 0. | D06, cartão de `domain` (ADR 0006; lugar e lista vazia no D05-105) |
| D05-51 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Erro de uso e falha inesperada saem 2. | D06, cartão do `cmd` (ADR 0006) |
| D05-61 | [0008](../../docs/adr/0008-estado-do-host.md) | O `cmd` lê `XDG_STATE_HOME` e passa a raiz ao `state` pelo construtor (AP-2). | D12, com o `state` (ADR 0008) |
| D05-65 | [0009](../../docs/adr/0009-contrato-de-plataforma.md) | O `cmd` detecta o WSL pelo kernel; sem interop, as partes Windows saem 2 no `check` e o `install` para antes delas. | D14, com o adaptador `wsl` (ADR 0009) |
| D05-66 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | O `ensure` espera a trava, com limite; `install` e `remove` falham na hora dizendo quem a segura. | D12, com a trava (ADR 0010) |
| D05-67 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | A trava é `flock(2)` num arquivo do diretório de estado. | D12, com a trava (ADR 0010) |
| D05-68 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | O `Exec` não tem limite padrão implícito: cada chamada declara o seu. | D06, cartão das portas (ADR 0010) |
| D05-73 | [0011](../../docs/adr/0011-cli-publica-como-api.md), [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | No `ensure` aninhado, o pai passa ao filho um token de posse emitido pelo `state`, válido só para a operação; desenho no 0010. | D12, com a trava (ADRs 0010 e 0011) |
| D05-82 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Mantém a falha das suítes que pedem `unshare -r` e garante o ambiente no host da CI já, sem esperar o D04: o job `gate` libera o user namespace sem privilégio no runner (o sysctl do AppArmor) antes do gate. Sai de "Dependem do D04". | implementado, cartão L3E (ADRs 0014 e 0019) |
| D05-90 | [0017](../../docs/adr/0017-governanca-protegida.md) | `gate` fica reservado no R4, aceito só no job `gate` do `ci.yml`. | implementado, cartão L4B (ADR 0017) |
| D05-91 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Um modo novo do `create.sh` recopia como root só o `verify.sh`, o `verify-sondas.sh` e o `vsock-probe.sh` numa distro existente e roda o `verify.sh`, com a descrição no `docs/agent-distro.md`. | implementado, cartão L4A (ADR 0019); o operador roda antes da prova real da sonda |
| D05-92 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Bootstrap do primeiro commit assinado no `docs/signing.md`: conferir o commit local, instalar com `--ref <sha local>` e assinar com `commit --amend -S`. | texto já escrito (`docs/signing.md`, seção 3, e ADR 0018) |
| D05-93 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | O principal do `allowed_signers` é um identificador que pode ser público, nunca e-mail da organização. Antes do uso, conferir que o `git verify-commit` aceita principal diferente do e-mail do committer (não provado). | texto já escrito (ADR 0018 e `docs/signing.md`); a conferência é do operador |
| D05-94 | [0017](../../docs/adr/0017-governanca-protegida.md) | O R3 compara o `gate.sh` por passo: recusa o passo cujo nome some; a edição dentro de um passo fica com o R2 e a revisão. | implementado, cartão L4B (ADR 0017) |
| D05-95 | [0017](../../docs/adr/0017-governanca-protegida.md) | O R3 recusa linha nova ou alterada com `shell:` ou `defaults:` em workflow, sem ADR novo. | implementado, cartão L4B (ADR 0017) |
| D05-96 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | Biblioteca do analisador (N2 do plano do D06): o analisador próprio usa `golang.org/x/tools/go/analysis`, em versão fixada, numa raiz própria fora do núcleo, registrada no `scripts/gate-packages.txt`; o detalhe vai no ADR 0024. | ADR 0024 (orquestrador), depois o cartão de lints do D06 |
| D05-97 | [0004](../../docs/adr/0004-tipo-secret.md) | Nome do método do `Secret` (N3): `Reveal()`. | D06, cartão do `Secret` (ADR 0004) |
| D05-98 | [0004](../../docs/adr/0004-tipo-secret.md) | Onde o `Reveal()` é permitido (N4 e N9): numa lista de pacotes, vazia no D06; nem o resultado nem o `Secret` vão direto a `fmt`, `log`, `slog`, `errors`, `t.Log`, `t.Error` e afins. | D06, cartão de lints (ADR 0004) |
| D05-99 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md), [0009](../../docs/adr/0009-contrato-de-plataforma.md) | Exceções de AP-2 e de plataforma (N6): o lint do AP-2 aceita `var ErrX = errors.New(...)` e `var _ I = (*T)(nil)`; o de plataforma aceita build constraint e `_linux.go` só em `internal/host/real`. | D06, cartão de lints (ADRs 0002 e 0009) |
| D05-100 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | O que é vocabulário para o lint do AP-5 (N7): todo tipo nomeado de `domain` com base `string` ou inteiro. | D06, cartão de lints (ADR 0002) |
| D05-101 | [0012](../../docs/adr/0012-estrategia-de-testes.md) | Alcance do "sem `eval`" (N8): todo `eval` em shell é proibido; o lint de caminho de outro repositório fica de fora até ter definição. | D06, cartão de lints (ADR 0012) |
| D05-102 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | De onde vem a versão (N10): `runtime/debug.ReadBuildInfo`, com a versão do módulo e o `vcs.revision`. | D06, cartão do `cmd` (ADR 0011) |
| D05-103 | [0008](../../docs/adr/0008-estado-do-host.md) | `state` no D06 (N11): só a interface, no ADR 0023; nenhuma implementação até o D12; o cartão condicional do `state` sai. | só texto (ADR 0008); a interface vai no ADR 0023 |
| D05-104 | [0009](../../docs/adr/0009-contrato-de-plataforma.md) | Tamanho da porta `Platform` (N12): mínima e cresce por ADR. O momento mudou no mesmo dia pela escolha 6 do ADR 0023: a porta e o vocabulário nascem com o primeiro adaptador (D12 e D14), não no D06. | primeiro adaptador (ADR 0009; ADR 0023, escolha 6) |
| D05-105 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Regra do código de saída (N13): mora em `domain`, como função pura; lista de itens vazia sai 2. | D06, cartão de `domain` (ADR 0006) |
| D05-106 | [0012](../../docs/adr/0012-estrategia-de-testes.md) | Lista do harness (N14): o pacote que compõe o registro (`app` ou `cmd`) passa a lista de providers ao `testkit` no teste de contrato. | D06, cartão do `testkit` (ADR 0012) |

**Extensão ratificada.** A L3B estendeu o verificador de termos aos cabeçalhos do commit e da tag (autor, committer, e-mail, assinatura) e ao título e à descrição do PR, além do que o D05-05 pedia. O operador ratificou a extensão em 2026-12-15; o [ADR 0016](../../docs/adr/0016-termos-proibidos.md) já a registra assim.

## Leva 4 (feita)

Os catorze itens decididos com código a fazer formaram a leva 4, nos cartões L4A (D05-18, 91), L4B (D05-07, 26, 90, 94, 95), L4C (D05-19 a 24) e L4D (D05-13). Todos tocam `scripts/` ou `.github/`, que são caminho de governança. Cada um que muda comportamento chega com um caso de teste, e todos tiram o "Ainda não implementado" do ADR. O D05-91 vem antes da prova real da sonda do vsock (D05-16).

| # | O que muda | Onde |
|---|---|---|
| D05-07 | lista de códigos de `# shellcheck disable=` aceitos sem ADR, só com motivo na mesma linha, começando com o `SC2329` | arquivo de dados novo em `scripts/governance/` (100644, com linha na tabela de auxiliares do ADR 0021), `scripts/governance/controls.sh` e `scripts/check-governance_controls_test.sh` (ADR 0017) |
| D05-13 | SHA-256 do `ssh-keygen.exe` no `.versions`, conferido antes de cada assinatura; hash diferente sai 2 sem assinar | `scripts/wsl-ssh-sign.versions`, `scripts/wsl-ssh-sign.sh`, `scripts/wsl-ssh-sign_test.sh` e `docs/signing.md` (ADR 0018) |
| D05-18 | busca do `wsl.exe` e do `cmd.exe` na união do `PATH` com os fixos | `scripts/agent-distro/verify.sh` e a suíte do verify (ADR 0019) |
| D05-19 | `runs-on: ubuntu-26.04` no job `gate` e nos dois jobs do `governance.yml` | `.github/workflows/ci.yml` e `.github/workflows/governance.yml` (ADR 0014) |
| D05-20 | validação da declaração inteira antes de qualquer efeito | `scripts/tools.sh` e `scripts/tools_test.sh` (ADR 0014) |
| D05-21 | teto de 400 linhas para `.awk` | `scripts/check-limits.sh` e a suíte dele (ADR 0015) |
| D05-22 | teto para shell sem `.sh`, pelo shebang | `scripts/check-limits.sh` e a suíte dele (ADR 0015); a regra do `.sh` minúsculo no catálogo fica para o primeiro hook (ADR 0005) |
| D05-23 | conferência das subpastas de `scripts/` com lista de entradas | `scripts/modes_test.sh` (ADR 0021) |
| D05-24 | recusa de `*_test.sh` em subpasta | `scripts/gate.sh` e `scripts/gate_test.sh` (ADR 0021) |
| D05-26 | biblioteca ausente sai 2 | `scripts/check-governance.sh` e a suíte dele (ADR 0021); cabe no mesmo cartão do 0017 que o D05-07 |
| D05-90 | `gate` reservado no R4, aceito só no job `gate` do `ci.yml` | `scripts/check-governance.sh` (lista dos nomes reservados) e `scripts/check-governance_names_test.sh` (ADR 0017) |
| D05-91 | modo do `create.sh` que, numa distro existente, recopia como root os três arquivos de um ref conferido e roda o `verify.sh` | `scripts/agent-distro/create.sh`, `scripts/agent-distro_test.sh` e `docs/agent-distro.md` (ADR 0019) |
| D05-94 | R3 compara o `gate.sh` por passo (o nome dado ao `run_step`) | `scripts/governance/gate-steps.awk`, `scripts/governance/controls.sh` e `scripts/check-governance_controls_test.sh` (ADR 0017) |
| D05-95 | R3 recusa `shell:` e `defaults:` novos ou alterados em workflow | `scripts/governance/disabling-lines.tsv`, a lista "Não pega" do `controls.sh` e `scripts/check-governance_controls_test.sh` (ADR 0017) |

## Antes de ligar o ruleset

Nenhum item em aberto. Os 15 foram decididos pelo operador em 2026-12-15 e estão em "Decididos". Para ligar o ruleset faltam a leva 4 (seção acima), a prova real da sonda do vsock pelo operador, com o modo do D05-91, e o passo a passo do D05-01 para o operador, com os campos do D05-02 e do D05-03.

## Antes do D06 (esqueleto)

Nenhum item em aberto. Os 14 foram decididos pelo operador em 2026-12-15 e estão em "Decididos", com os nove de "Antes do M1" que o D06 usa (D05-49, 50, 51, 61, 65, 66, 67, 68 e 73) e os pontos novos D05-96 a 106. Para começar o D06 faltam o ADR 0023 e o ADR 0024, com o aceite do operador (seção abaixo).

## Processo do D06

Decidido pelo operador em 2026-12-15, a partir do plano da leva do D06. É processo da leva, não decisão de ADR:
- **ADR 0023 antes dos cartões** (N1). O orquestrador escreve o ADR 0023 com as assinaturas Go do D06 (`domain`, portas de `host`, interface de provider, `Event`, envelope e a interface do `state`, D05-103) antes de qualquer cartão, e o ADR entra no primeiro commit da `m0/d06`. O verificador de governança (R5) recusa o PR que muda `internal/domain/**` sem acrescentar um ADR. O ADR 0024 (D05-96) vem junto, antes do cartão de lints.
- **PR único** (N1). Os cartões integram na branch `m0/d06`, e a leva vai à `main` num PR único a partir dela.
- **Fechamento pelo gate** (N15). Nenhuma área do D06 tem e2e real. Cada cartão fecha pelo gate verde e pelo check `gate` `success` no SHA final do PR da leva. O hello do D07 é o e2e da leva: se ele falhar, o D06 reabre. É exceção, decidida pelo operador, ao HARD GATE "cartão só fecha com o e2e real da área".
- **Posse de linhas** (N20). O código e os testes de cada cartão são disjuntos; ADRs e regras não, porque o ADR e a regra mudam no mesmo commit do código. Cada cartão muda só as linhas que o plano da leva lhe dá, e o orquestrador junta as linhas vizinhas na integração, sem mudar o sentido.

## Antes do M1

| # | ADR | Decisão | Recomendação | Custo e risco |
|---|---|---|---|---|
| D05-44 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md), [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Efeitos permitidos por comando além do `check` e do `doctor --fix`. | A tabela do 0003: `install` sem `destructive` salvo plano e confirmação, `ensure` só sobe, `step run` declara o efeito, `remove` só com `--apply`. | O `step` passa a declarar efeito no TOML (muda o 0007); sem tabela, o `install` pode remover sem plano. |
| D05-45 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Formato da entrada do hook. | JSON no stdin, com envelope versionado; env só para o mínimo (pasta do projeto, id do step). | Hook em shell precisa ler JSON; só env vira texto reinterpretado por cada hook. |
| D05-46 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Hook pode chamar sudo no `run` e no `script`? | Não; o que precisa de privilégio vira driver, pelas regras de sudoers e polkit. | Alguns steps viram Go; com sudo, o hook vira caminho de elevação sem efeito declarado. |
| D05-47 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Como tratar código fora de 0, 1 e 2, morte por sinal e timeout do hook. | Os três saem 2, "não verificado". | Baixo; tratar como 1 faz um hook quebrado parecer achado do projeto. |
| D05-48 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Hook com saída que não é schema 1 válido. | O item sai 2 e a mensagem cita o hook, sem repetir a saída bruta. | Menos detalhe para depurar; repetir a saída pode vazar segredo. |
| D05-52 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | O que conta como mudança compatível do schema. | Campo opcional novo e `state` novo com regra de código definida não mudam o número. | O consumidor precisa ignorar o que não conhece. |
| D05-53 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Nome da chave da faixa do devstack em `project`. | `project.devstack`. | Custo baixo; risco só de nome. |
| D05-54 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Faixa × lock com vários projetos registrados. | Em desenvolvimento o binário cabe na faixa de todos; em prod vale a versão exata do lock. | Um projeto atrasado segura os outros; lock por projeto põe dois binários no mesmo estado. |
| D05-55 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Schema desconhecido e chave desconhecida no TOML. | Os dois são erro do `validate`, com o caminho da chave. | Projeto com chave nova não roda num devstack velho; só avisar esconde erro de digitação. |
| D05-56 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Como o perfil de projeto com `inherit = true` desliga uma seção. | Decidir no D12, com teste de tabela; a forma entra no schema gerado. | Adiado para o D12. |
| D05-57 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | `profiles.prod` com `inherit = true` explícito. | Erro do `validate`. | Baixo; trocar o valor em silêncio engana o autor. |
| D05-58 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Incluir o `.devstack/devstack.lock` na lista do que o devstack escreve no projeto. | Incluir, escrito só pelo comando de atualização. | Sem custo; sem isso o comando viola o contrato do 0007. |
| D05-59 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md), [0011](../../docs/adr/0011-cli-publica-como-api.md) | Nome do comando que atualiza os locks. | Decidir no D12; entra no help gerado. | Adiado para o D12. |
| D05-60 | [0008](../../docs/adr/0008-estado-do-host.md) | Formato e versão dos arquivos de estado. | JSON, um arquivo por item, com campo `schema` e migração só pelo `state`. | Escrever migração quando mudar; sem versão, um binário novo lê estado velho errado. |
| D05-62 | [0008](../../docs/adr/0008-estado-do-host.md) | Dois registros com o mesmo `project.id` em pastas diferentes. | O `project add` recusa. | Um segundo clone do mesmo projeto precisa de outro id. |
| D05-63 | [0008](../../docs/adr/0008-estado-do-host.md) | Retenção do journal. | Guardar a última operação completa e as incompletas; decidir no D12. | Adiado para o D12. |
| D05-64 | [0009](../../docs/adr/0009-contrato-de-plataforma.md) | Como o `wsl` reusa o `linux`, se o `depguard` proíbe a importação. | Composição no `cmd`: o `wsl` recebe o `linux` pelo construtor e delega. | O contrato expõe o que o `wsl` delega; liberar a importação acopla adaptadores. |
| D05-69 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | Encerramento da árvore de processos no limite. | Grupo próprio; SIGTERM ao grupo, espera curta e SIGKILL; a espera se fixa no D12. | Baixo; o número da espera fica para o D12. |
| D05-70 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | Política de transição da CLI como API. | Semver; mudança só em versão maior, com o comando antigo aceito e avisando por uma versão menor antes. | Dois caminhos por um tempo; sem política, a app-a quebra num deploy. |
| D05-71 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | Flags de `ensure`, `step run`, `check` e `doctor`. | Os quatro aceitam `--project` e `--json`; `--profile` só no `check`; decidir no D12. | Baixo; sem fixar, a API pública fica desigual. |
| D05-72 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | Nome do serviço em `ensure`. | O id da seção `services` do `devstack.toml`, validado contra o catálogo. | Baixo. |
| D05-74 | [0012](../../docs/adr/0012-estrategia-de-testes.md) | Onde mora o harness do e2e Linux (bloqueia o D07). | Testes Go em `e2e/` com build tag, com a raiz no `gate-packages.txt` por ADR. | Um ADR e uma linha; scripts em bash fariam parse de JSON em bash. |
| D05-75 | [0012](../../docs/adr/0012-estrategia-de-testes.md) | Cartão do seletor do conjunto afetado do e2e WSL. | D11, junto com o orquestrador da VM. | Baixo. |
| D05-76 | [0013](../../docs/adr/0013-hooks-de-ia.md) | Linguagem e lugar dos hooks de IA (D08). | Bash em `scripts/`, chamado pelo `gate.sh`. | Limite de 400 linhas e testes em shell; Go pediria raiz nova e ADR. |
| D05-77 | [0013](../../docs/adr/0013-hooks-de-ia.md) | O `adversarial-review` aceita `//nolint` com ADR no mesmo diff? | Sim, pelo mesmo critério do verificador de governança. | Reler a regra do R3; recusar ensina o agente a contornar o hook. |
| D05-78 | [0013](../../docs/adr/0013-hooks-de-ia.md) | Hook do Claude Code para os hooks de IA. | Hook pós-edição que chama o mesmo script com o arquivo editado. | Baixo; o caminho já é de governança. |
| D05-79 | [0013](../../docs/adr/0013-hooks-de-ia.md) | Saída para humano dos hooks de IA. | Aceitam `--json`; sem ele imprimem `caminho: mensagem`. | Baixo; mantém o gate legível. |

## Dependem do D04 (experimento do container e do bwrap)

| # | ADR | Decisão | Recomendação | Custo e risco |
|---|---|---|---|---|
| D05-80 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md), [0012](../../docs/adr/0012-estrategia-de-testes.md) | Flags do `bwrap` e opções do container e do host da CI (seccomp, AppArmor, namespace de usuário). | Rodar o D04 antes do aceite e escrever o resultado nos dois ADRs, com um teste negativo de cada propriedade. | Os dois ADRs não podem ser aceitos antes; se já aceitos, pede ADR novo. |
| D05-81 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) | Como decidir que o `bwrap` está usável. | Rodar um comando trivial no `bwrap` com as mesmas opções antes do código do projeto. | Um processo a mais por `check`; só procurar o binário vira falha do projeto quando o AppArmor bloqueia. |

## Podem esperar o marco que usa (M2+)

| # | ADR | Decisão | Recomendação | Custo e risco |
|---|---|---|---|---|
| D05-83 | [0004](../../docs/adr/0004-tipo-secret.md) | `Secret` em variável de ambiente ou argv de hook. | Proibir; o hook recebe por stdin ou arquivo 0600. | Clientes que só leem env pedem arquivo de opções; env é legível no `/proc`. |
| D05-84 | [0004](../../docs/adr/0004-tipo-secret.md) | Zerar o valor do segredo na memória. | Não prometer, porque o Go não garante que a cópia some. | Sem custo; prometer seria falso. |
| D05-85 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Hook de catálogo em PowerShell. | Não permitir até haver consumidor; a parte Windows fica no adaptador `wsl`. | Sem custo; adiado. |
| D05-86 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Migração do `doctor` da app-a para o novo código 2 e os novos campos. | Cartão da decisão 21 no M4, antes da A17-M4. | Durante a transição, um `"schema": 1` pode estar no formato antigo. |
| D05-87 | [0009](../../docs/adr/0009-contrato-de-plataforma.md) | Código de "plataforma não suportada" no `macos`. | Erro tipado de `domain`, traduzido para código 1 antes de qualquer efeito. | Baixo; o código 2 confundiria falta de suporte com verificação incompleta. |
| D05-88 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | Nome das flags de `destructive` na retomada e no `remove`. | Uma flag por classe (`--include-packages`, `--include-data`, `--include-adopted`) e confirmação por item no TTY; sem TTY, recusa; ADR novo no M4. | Um ADR novo que complementa o 0011. |
| D05-89 | [0020](../../docs/adr/0020-nao-objetivos-e-sinais.md) | Exceções previstas ao sinal de frota: sshd do M3 e chaves SSH depois do M4. | Um ADR de exceção na abertura de cada marco, com o escopo mais estreito possível. | Atrito por marco; tirar `ssh` da tabela perde o sinal de frota mais comum. |

## Contagem

| Grupo | Itens |
|---|---|
| Antes de ligar o ruleset | 0 |
| Antes do D06 (esqueleto) | 0 |
| Antes do M1 | 27 |
| Dependem do D04 | 2 |
| Podem esperar o marco que usa (M2+) | 7 |
| **Em aberto** | **36** |
| Decididos (2026-12-15) | 70 |
| **Total** | **106** |
