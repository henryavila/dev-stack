# Decisões em aberto do D05 (2026-12-15)

Os ADRs 0001–0021 estão propostos. Cada um só é aceito quando os itens dele forem decididos. Este arquivo junta os itens, agrupados pelo momento em que bloqueiam.

O ADR 0022 já foi aceito e não tem itens em aberto. Um item que aparece em mais de um ADR entra uma vez só, com todos os ADRs na coluna ADR.

## Para decidir primeiro

Os 8 itens prioritários (D05-01, 04, 05, 06, 16, 27, 28 e 39) foram decididos pelo operador em 2026-12-15. Na mesma data, à tarde, ele decidiu o D05-82 e, em lote pela recomendação, os D05-08, 10, 11, 12, 15, 18, 20, 21, 22, 24, 25 e 26. Todos estão em "Decididos".

À noite, ele decidiu pela recomendação os 15 de "Antes de ligar o ruleset": D05-02, 03, 07, 09, 13, 14, 17, 19 e 23 e os achados novos D05-90 a D05-95. Nos D05-19 e D05-23, a recomendação foi revista antes da pergunta: a imagem fixada é a `ubuntu-26.04`, não a `ubuntu-24.04` que o ADR recomendava, e as subpastas seguem uma lista de entradas, porque a regra antiga reprovaria o `verify-sondas.sh` da L3A. Nenhum item bloqueia mais o ruleset; os próximos a decidir são os de "Antes do D06".

## Decididos

Em todos, o operador escolheu a recomendação. Cada decisão está registrada na seção "Decisão" do ADR, com a marca "(decidido pelo operador em 2026-12-15, D05-NN)". A coluna Implementação diz onde ela está:
- **Implementado na leva 3:** D05-04 e 05 (cartão L3B), 06 (L3C), 16 (L3A), 28 (L3D) e 82 (L3E), na `main` com a CI verde. A prova real da sonda do D05-16 continua com o operador, na distro, e pede antes o modo do D05-91.
- **Só texto:** D05-08, 09, 10, 11, 12, 14, 15, 17 e 25. O ADR e, quando era o caso, o escopo (`2026-12-14-devstack-escopo.md`) já dizem o decidido; não há código a fazer.
- **Texto já escrito:** D05-92 e 93, no ADR 0018 e no `docs/signing.md`. O D05-93 pede ao operador uma conferência antes do primeiro `allowed_signers`.
- **Campo do ruleset:** D05-02 e 03 entram no passo a passo do D05-01; o ADR já diz o decidido. Os comentários do D05-02 no `governance.yml` e no `check-governance.sh` mudam com o D05-19.
- **Próxima leva de código:** D05-07, 13, 18, 19, 20, 21, 22, 23, 24, 26, 90, 91, 94 e 95 (seção abaixo). O ADR diz "Ainda não implementado", e o código atual continua com a brecha até lá.
- **Outros cartões:** D05-01 (operador, depois da sonda), 27 (lints com o D06) e 39 (D06). O ADR de cada um diz o que ainda não foi feito.

| # | ADR | Decisão do operador | Implementação |
|---|---|---|---|
| D05-01 | [0017](../../docs/adr/0017-governanca-protegida.md) | O orquestrador prepara um passo a passo para o operador: commit do `.github/allowed_signers` com a chave principal e a de reserva, e ruleset da `main` com os checks `governance-verifier`, `terms-verifier` e `gate` obrigatórios, só merge commit e origem dos checks fixada no app do GitHub Actions. Quem liga é o operador, só depois que a sonda do D05-16 passar. | operador, depois da sonda |
| D05-02 | [0017](../../docs/adr/0017-governanca-protegida.md) | O ruleset exige branch atualizada antes do merge; a fila de merge fica descartada. No `merge_group`, o workflow vem do commit da fila, que inclui o PR, e o `governance.yml` não lê esse evento. | campo do ruleset no passo a passo do D05-01 (ADR 0017); os comentários do `governance.yml` e do `check-governance.sh` mudam com o D05-19 |
| D05-03 | [0016](../../docs/adr/0016-termos-proibidos.md), [0017](../../docs/adr/0017-governanca-protegida.md) | O ruleset exige PR para a `main`, sem bypass. Quando ele ligar, as levas fecham por PR, com a aprovação assinada, e não mais por push direto. | campo do ruleset no passo a passo do D05-01 (ADRs 0016 e 0017) |
| D05-04 | [0016](../../docs/adr/0016-termos-proibidos.md) | O `terms-verifier` confere a árvore de cada commit de `base..head` do PR, não só a do head. | implementado, cartão L3B (ADR 0016) |
| D05-05 | [0016](../../docs/adr/0016-termos-proibidos.md) | O `pre-push` e o `terms-verifier` conferem também a mensagem de commit, a mensagem de tag anotada e o nome da ref, com a mesma saída sem termo. | implementado, cartão L3B (ADR 0016) |
| D05-06 | [0017](../../docs/adr/0017-governanca-protegida.md) | A pasta `.ai/memory/` inteira vira caminho de governança. | implementado, cartão L3C (ADR 0017) |
| D05-07 | [0017](../../docs/adr/0017-governanca-protegida.md) | Lista de `# shellcheck disable=` permitidos sem ADR, em `scripts/governance/`, com motivo na mesma linha, só com o `SC2329`. | próxima leva de código |
| D05-08 | [0017](../../docs/adr/0017-governanca-protegida.md) | Os falsos positivos do R4 (`needs: [` em várias linhas e `name:` com `\` em aspas duplas) ficam aceitos; o autor reescreve a linha. | só texto (ADR 0017) |
| D05-09 | [0017](../../docs/adr/0017-governanca-protegida.md) | Só a assinatura: o head de aprovação não precisa ser vazio. | só texto (ADR 0017) |
| D05-10 | [0017](../../docs/adr/0017-governanca-protegida.md) | Vale o código: o R4 reserva os dois nomes de check, `governance-verifier` e `terms-verifier`; o escopo passa a dizer "os nomes". | só texto (ADR 0017 e escopo) |
| D05-11 | [0017](../../docs/adr/0017-governanca-protegida.md) | Vale o código: `scripts/` inteira e os arquivos e pastas de agente em qualquer pasta são governança; o escopo passa a citá-los, com a `.ai/memory/` da D05-06. | só texto (ADR 0017 e escopo) |
| D05-12 | [0017](../../docs/adr/0017-governanca-protegida.md) | Vale o código: o R5 pega `go.mod` e `go.work` em qualquer pasta e `.go` novo fora de `internal/` e `cmd/`; o escopo passa a citá-los. | só texto (ADR 0017 e escopo) |
| D05-13 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Guardar no `.versions` e conferir a cada assinatura o SHA-256 do `ssh-keygen.exe` instalado. | próxima leva de código |
| D05-14 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Trocar a versão do OpenSSH basta o `.versions`, sem ADR novo. | só texto (ADR 0018) |
| D05-15 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Vale o código e o doc: a aprovação usa `git commit-tree -S`; o escopo passa a citá-lo no lugar de `commit -S --allow-empty`. | só texto (ADR 0018 e escopo) |
| D05-16 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Antes do ruleset, uma sonda no `verify.sh` tenta alcançar o servidor 9P do Windows pelo vsock e falha se conectar. Se conectar de verdade, o desenho da distro muda (por exemplo, outra VM) num ADR novo. | implementado, cartão L3A (ADR 0019); prova real com o operador |
| D05-17 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Os cinco itens não provados da distro (leitura direta, rede local, NAT, OSC 52 e primeira abertura do Ubuntu) ficam como limite aceito. | só texto (ADR 0019) |
| D05-18 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | O `verify.sh` procura o `wsl.exe` e o `cmd.exe` na união do `PATH` de quem chamou com os diretórios fixos do sistema; `PATH` vazio conta como só os fixos. | próxima leva de código |
| D05-19 | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | O `ci.yml` fixa `ubuntu-26.04`, e o `governance.yml` sobe para `ubuntu-26.04` junto, para os dois ficarem iguais. A CI ficou verde na 26.04 em 2026-12-15. | próxima leva de código |
| D05-20 | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | O `tools.sh` valida a declaração inteira logo depois de ler o arquivo, antes de criar pasta ou baixar. | próxima leva de código |
| D05-21 | [0015](../../docs/adr/0015-limites-e-cobertura.md) | O `check-limits.sh` mede só o tamanho dos `.awk` do gate (≤ 400 linhas). | próxima leva de código |
| D05-22 | [0005](../../docs/adr/0005-hooks-como-processo.md), [0015](../../docs/adr/0015-limites-e-cobertura.md) | 0015: o `check-limits.sh` mede o shell sem `.sh` pelo mesmo critério de shebang do shellcheck. 0005: em `catalog/` e `packs/`, o hook usa `.sh` minúsculo, conferido quando o primeiro hook entrar. | próxima leva de código (a parte do catálogo, com o primeiro hook) |
| D05-23 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | O `modes_test.sh` confere as subpastas com lista de entradas: `create`, `setup`, `verify` e `vsock-probe` em 100755; o resto das subpastas (inclusive `terms/` e `gate/`) em 100644. | próxima leva de código |
| D05-24 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | O gate recusa `*_test.sh` em subpasta de `scripts/`. | próxima leva de código |
| D05-25 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | Os dois nomes atuais das bibliotecas de teste das subpastas ficam aceitos. | só texto (ADR 0021) |
| D05-26 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | O `check-governance.sh` confere as bibliotecas antes do `source` e sai 2 sem elas. | próxima leva de código |
| D05-27 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md), [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md), [0004](../../docs/adr/0004-tipo-secret.md), [0008](../../docs/adr/0008-estado-do-host.md), [0009](../../docs/adr/0009-contrato-de-plataforma.md), [0012](../../docs/adr/0012-estrategia-de-testes.md), [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | Os lints do D01 que faltam (AP-2, AP-5, AP-14, motor atrás de `tee`, plataforma, caminho absoluto, segredo, assert de texto, sem `eval`, sem `grep -q` em pipe, sem caminho de outro repositório) entram num cartão de gate próprio, com fixtures negativas, na mesma leva do D06. Plataforma e caminho absoluto ficam proibidos fora de `internal/platform/`. O segredo é vigiado por um analisador próprio, não pelo `forbidigo`. | cartão de lints com o D06 |
| D05-28 | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md), [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | A árvore de `internal/` fica fechada: cada linha do `scripts/gate-packages.txt` vira pacote exato, e a lista nomeia os dez providers, os três adaptadores e `ui/cli`. Subpacote novo pede ADR e uma linha na lista. | implementado, cartão L3D (ADRs 0001, 0002 e 0014) |
| D05-39 | [0004](../../docs/adr/0004-tipo-secret.md) | O `Secret` implementa `fmt.Formatter` e `slog.LogValuer` com máscara fixa; `MarshalJSON` e `MarshalText` falham; o valor só sai por um método de nome único, que o analisador do D05-27 vigia. | D06 (Secret) |
| D05-82 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Mantém a falha das suítes que pedem `unshare -r` e garante o ambiente no host da CI já, sem esperar o D04: o job `gate` libera o user namespace sem privilégio no runner (o sysctl do AppArmor) antes do gate. Sai de "Dependem do D04". | implementado, cartão L3E (ADRs 0014 e 0019) |
| D05-90 | [0017](../../docs/adr/0017-governanca-protegida.md) | `gate` fica reservado no R4, aceito só no job `gate` do `ci.yml`. | próxima leva de código |
| D05-91 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Um modo novo do `create.sh` recopia como root só o `verify.sh`, o `verify-sondas.sh` e o `vsock-probe.sh` numa distro existente e roda o `verify.sh`, com a descrição no `docs/agent-distro.md`. | próxima leva de código, antes da prova real da sonda |
| D05-92 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Bootstrap do primeiro commit assinado no `docs/signing.md`: conferir o commit local, instalar com `--ref <sha local>` e assinar com `commit --amend -S`. | texto já escrito (`docs/signing.md`, seção 3, e ADR 0018) |
| D05-93 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | O principal do `allowed_signers` é um identificador que pode ser público, nunca e-mail da organização. Antes do uso, conferir que o `git verify-commit` aceita principal diferente do e-mail do committer (não provado). | texto já escrito (ADR 0018 e `docs/signing.md`); a conferência é do operador |
| D05-94 | [0017](../../docs/adr/0017-governanca-protegida.md) | O R3 compara o `gate.sh` por passo: recusa o passo cujo nome some; a edição dentro de um passo fica com o R2 e a revisão. | próxima leva de código |
| D05-95 | [0017](../../docs/adr/0017-governanca-protegida.md) | O R3 recusa linha nova ou alterada com `shell:` ou `defaults:` em workflow, sem ADR novo. | próxima leva de código |

**Extensão ratificada.** A L3B estendeu o verificador de termos aos cabeçalhos do commit e da tag (autor, committer, e-mail, assinatura) e ao título e à descrição do PR, além do que o D05-05 pedia. O operador ratificou a extensão em 2026-12-15; o [ADR 0016](../../docs/adr/0016-termos-proibidos.md) já a registra assim.

## Próxima leva de código

Os catorze itens decididos com código a fazer formam a leva 4 (um cartão ou mais, se o orquestrador dividir). Todos tocam `scripts/` ou `.github/`, que são caminho de governança. Cada um que muda comportamento chega com um caso de teste, e todos tiram o "Ainda não implementado" do ADR. O D05-91 vem antes da prova real da sonda do vsock (D05-16).

| # | O que muda | Onde |
|---|---|---|
| D05-07 | lista de códigos de `# shellcheck disable=` aceitos sem ADR, só com motivo na mesma linha, começando com o `SC2329` | arquivo de dados novo em `scripts/governance/` (100644, com linha na tabela de auxiliares do ADR 0021), `scripts/governance/controls.sh` e `scripts/check-governance_controls_test.sh` (ADR 0017) |
| D05-13 | SHA-256 do `ssh-keygen.exe` no `.versions`, conferido antes de cada assinatura; hash diferente sai 2 sem assinar | `scripts/wsl-ssh-sign.versions`, `scripts/wsl-ssh-sign.sh`, `scripts/wsl-ssh-sign_test.sh` e `docs/signing.md` (ADR 0018) |
| D05-18 | busca do `wsl.exe` e do `cmd.exe` na união do `PATH` com os fixos | `scripts/agent-distro/verify.sh` e a suíte do verify (ADR 0019) |
| D05-19 | `runs-on: ubuntu-26.04` no job `gate` e nos dois jobs do `governance.yml`; junto, os comentários de cabeçalho do `governance.yml` e do `check-governance.sh` passam a dizer branch atualizada, sem fila de merge (D05-02) | `.github/workflows/ci.yml`, `.github/workflows/governance.yml` e `scripts/check-governance.sh` (ADRs 0014 e 0017) |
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

| # | ADR | Decisão | Recomendação | Custo e risco |
|---|---|---|---|---|
| D05-29 | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md) | Como garantir a pureza de `plan`, `resolve` e `domain`. | Regra do `depguard` que nega a biblioteca padrão com IO, com fixture, no cartão do D05-27. | Manter a lista; um pacote de IO esquecido passa (a lista de permissão é mais segura e mais cara). |
| D05-30 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | Teto de linhas por pacote. | A tabela proposta, conferida pelo `check-limits.sh` e revista por ADR no fim do M1. | Um ADR por ajuste e números sem base medida; só o total deixa um pacote crescer sem sinal. |
| D05-31 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | `app` pode importar `domain`, como o `.golangci.yml` já permite? | Aceitar e incluir `domain` na linha de `app`. | Só texto do ADR; tirar a permissão impede `app` de usar os tipos que orquestra. |
| D05-32 | [0015](../../docs/adr/0015-limites-e-cobertura.md) | As regras de arquivo gerado do golangci e do `check-limits` divergem. | O `check-limits` acusa o `.go` com o cabeçalho de gerado fora da primeira linha útil. | Um caso no `measure.awk` e um teste; hoje uma função longa escapa do `funlen`. |
| D05-33 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md), [0015](../../docs/adr/0015-limites-e-cobertura.md) | Como recusar um `.go` escrito à mão com cabeçalho de gerado forjado. | Os ADRs divergem. 0002: o gerador mora no repositório e o gate confere que todo gerado é reproduzido por ele. 0015: aceitar o limite até existir código gerado. | Um passo a mais no job de fonte única; aceitar deixa a recusa só com a governança (0017). |
| D05-34 | [0020](../../docs/adr/0020-nao-objetivos-e-sinais.md) | Qual o sinal do não-objetivo "Linux nativo e Mac". | Os lints de plataforma do D05-27, citados no `docs/SPEC.md` quando existirem. | Sem verificador novo; só revisão deixa código de plataforma vazar. |
| D05-35 | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md) | Como verificar o mapa tipo ↔ provider. | O harness de contrato do `testkit` compara os providers registrados com os tipos de `domain`. | Um teste a mais no D06; sem ele, o tipo sem provider volta em silêncio. |
| D05-36 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) | Formato da declaração dos comandos de observação de cada provider. | Lista de programas e prefixos de argumentos, entregue no construtor do `Exec` só leitura. | Decidir no D06; deixar a cada provider gera formatos soltos (AP-4). |
| D05-37 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) | `Observe` recebe só portas de leitura também no `install`? | Sim, em todos os comandos. | Nenhum custo além do D06; sem isso, um `Observe` que escreve só quebra no `check`. |
| D05-38 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) | Como garantir que toda `Action` tem `Effect`. | O valor zero de `Effect` é inválido e o executor recusa, com teste no D06. | Barato; com construtor obrigatório, uma `Action` literal escapa. |
| D05-40 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Campos do envelope schema 1. | Obrigatórios `schema`, `exit` e `items`; no item, `id` e `state`; `command` no lugar de `script`; `scope` sai. | O `doctor` da app-a ajusta um campo; manter `script` não diz nada fora do motor antigo. |
| D05-41 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Número do schema: reaproveitar o 1 ou começar no 2. | Reaproveitar o 1 como definição nova. | Na transição, um `"schema": 1` pode estar no formato antigo; o 2 obriga a renomear escopo e contrato. |
| D05-42 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Gerar do código o JSON Schema da saída. | Gerar das structs de `ui/cli`, publicar em `docs/` e conferir na CI, a partir do D06. | Um gerador e um passo de CI; sem ele, doc e código divergem. |
| D05-43 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | `devstack version --json` entra na API estável? | Sim, com o schema 1. | Custo baixo; o hello do D07 depende dele. |

## Antes do M1

| # | ADR | Decisão | Recomendação | Custo e risco |
|---|---|---|---|---|
| D05-44 | [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md), [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Efeitos permitidos por comando além do `check` e do `doctor --fix`. | A tabela do 0003: `install` sem `destructive` salvo plano e confirmação, `ensure` só sobe, `step run` declara o efeito, `remove` só com `--apply`. | O `step` passa a declarar efeito no TOML (muda o 0007); sem tabela, o `install` pode remover sem plano. |
| D05-45 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Formato da entrada do hook. | JSON no stdin, com envelope versionado; env só para o mínimo (pasta do projeto, id do step). | Hook em shell precisa ler JSON; só env vira texto reinterpretado por cada hook. |
| D05-46 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Hook pode chamar sudo no `run` e no `script`? | Não; o que precisa de privilégio vira driver, pelas regras de sudoers e polkit. | Alguns steps viram Go; com sudo, o hook vira caminho de elevação sem efeito declarado. |
| D05-47 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Como tratar código fora de 0, 1 e 2, morte por sinal e timeout do hook. | Os três saem 2, "não verificado". | Baixo; tratar como 1 faz um hook quebrado parecer achado do projeto. |
| D05-48 | [0005](../../docs/adr/0005-hooks-como-processo.md) | Hook com saída que não é schema 1 válido. | O item sai 2 e a mensagem cita o hook, sem repetir a saída bruta. | Menos detalhe para depurar; repetir a saída pode vazar segredo. |
| D05-49 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Valor de `state` para "não verificado". | `unverified`, junto de `ok`, `fail`, `warn`, `skip` e `action`. | O sentido de `action` só se confirma no relatório do D10. |
| D05-50 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Relação entre `exit` e os itens. | 2 se algum item é `unverified`; senão 1 se algum é `fail`; senão 0. | Baixo; deixar o 1 vencer esconde que parte do host nem foi vista. |
| D05-51 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | Código de erro de uso e de falha inesperada. | Saem 2, como o `gate.sh`. | Baixo; nada foi verificado. |
| D05-52 | [0006](../../docs/adr/0006-saida-schema-1-e-codigos-de-saida.md) | O que conta como mudança compatível do schema. | Campo opcional novo e `state` novo com regra de código definida não mudam o número. | O consumidor precisa ignorar o que não conhece. |
| D05-53 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Nome da chave da faixa do devstack em `project`. | `project.devstack`. | Custo baixo; risco só de nome. |
| D05-54 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Faixa × lock com vários projetos registrados. | Em desenvolvimento o binário cabe na faixa de todos; em prod vale a versão exata do lock. | Um projeto atrasado segura os outros; lock por projeto põe dois binários no mesmo estado. |
| D05-55 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Schema desconhecido e chave desconhecida no TOML. | Os dois são erro do `validate`, com o caminho da chave. | Projeto com chave nova não roda num devstack velho; só avisar esconde erro de digitação. |
| D05-56 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Como o perfil de projeto com `inherit = true` desliga uma seção. | Decidir no D12, com teste de tabela; a forma entra no schema gerado. | Adiado para o D12. |
| D05-57 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | `profiles.prod` com `inherit = true` explícito. | Erro do `validate`. | Baixo; trocar o valor em silêncio engana o autor. |
| D05-58 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) | Incluir o `.devstack/devstack.lock` na lista do que o devstack escreve no projeto. | Incluir, escrito só pelo comando de atualização. | Sem custo; sem isso o comando viola o contrato do 0007. |
| D05-59 | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md), [0011](../../docs/adr/0011-cli-publica-como-api.md) | Nome do comando que atualiza os locks. | Decidir no D12; entra no help gerado. | Adiado para o D12. |
| D05-60 | [0008](../../docs/adr/0008-estado-do-host.md) | Formato e versão dos arquivos de estado. | JSON, um arquivo por item, com campo `schema` e migração só pelo `state`. | Escrever migração quando mudar; sem versão, um binário novo lê estado velho errado. |
| D05-61 | [0008](../../docs/adr/0008-estado-do-host.md) | Onde fica o estado. | O `cmd` lê `XDG_STATE_HOME` e passa a raiz ao `state` pelo construtor (AP-2). | Custo baixo; ignorar põe o estado fora do lugar configurado. |
| D05-62 | [0008](../../docs/adr/0008-estado-do-host.md) | Dois registros com o mesmo `project.id` em pastas diferentes. | O `project add` recusa. | Um segundo clone do mesmo projeto precisa de outro id. |
| D05-63 | [0008](../../docs/adr/0008-estado-do-host.md) | Retenção do journal. | Guardar a última operação completa e as incompletas; decidir no D12. | Adiado para o D12. |
| D05-64 | [0009](../../docs/adr/0009-contrato-de-plataforma.md) | Como o `wsl` reusa o `linux`, se o `depguard` proíbe a importação. | Composição no `cmd`: o `wsl` recebe o `linux` pelo construtor e delega. | O contrato expõe o que o `wsl` delega; liberar a importação acopla adaptadores. |
| D05-65 | [0009](../../docs/adr/0009-contrato-de-plataforma.md) | Detecção da plataforma e WSL sem interop. | Detectar o WSL pelo kernel; sem interop, as partes Windows saem 2 no `check` e o `install` para antes delas. | Baixo; sem decidir, o adaptador errado é escolhido em silêncio na distro dos agentes. |
| D05-66 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | Trava ocupada: esperar ou falhar. | O `ensure` espera, com limite; `install` e `remove` falham na hora dizendo quem segura a trava. | Todos esperarem esconde um `install` travado. |
| D05-67 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | Mecanismo da trava. | `flock(2)` num arquivo do diretório de estado. | Baixo; arquivo com PID pede detectar PID morto e reusado. |
| D05-68 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | Limite padrão do `Exec`. | Sem padrão implícito; cada chamada declara o seu. | Um campo a mais por chamada; um padrão global é mais fácil de errar. |
| D05-69 | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | Encerramento da árvore de processos no limite. | Grupo próprio; SIGTERM ao grupo, espera curta e SIGKILL; a espera se fixa no D12. | Baixo; o número da espera fica para o D12. |
| D05-70 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | Política de transição da CLI como API. | Semver; mudança só em versão maior, com o comando antigo aceito e avisando por uma versão menor antes. | Dois caminhos por um tempo; sem política, a app-a quebra num deploy. |
| D05-71 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | Flags de `ensure`, `step run`, `check` e `doctor`. | Os quatro aceitam `--project` e `--json`; `--profile` só no `check`; decidir no D12. | Baixo; sem fixar, a API pública fica desigual. |
| D05-72 | [0011](../../docs/adr/0011-cli-publica-como-api.md) | Nome do serviço em `ensure`. | O id da seção `services` do `devstack.toml`, validado contra o catálogo. | Baixo. |
| D05-73 | [0011](../../docs/adr/0011-cli-publica-como-api.md), [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) | Chamada aninhada de `ensure` dentro de `install` ou `doctor --fix`, que hoje faria deadlock na trava. | O pai passa ao filho um token de posse emitido pelo `state`, válido só para a operação; desenho no 0010. | Um canal a mais entre pai e filho; só observar faz o step falhar dentro do `install`. |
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
| Antes do D06 (esqueleto) | 14 |
| Antes do M1 | 36 |
| Dependem do D04 | 2 |
| Podem esperar o marco que usa (M2+) | 7 |
| **Em aberto** | **59** |
| Decididos (2026-12-15) | 36 |
| **Total** | **95** |
