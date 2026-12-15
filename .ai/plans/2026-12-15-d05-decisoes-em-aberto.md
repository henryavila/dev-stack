# Decisões em aberto do D05 (2026-12-15)

Os ADRs 0001–0021 estão propostos. Cada um só é aceito quando os itens dele forem decididos. Este arquivo junta os itens, agrupados pelo momento em que bloqueiam.

O ADR 0022 já foi aceito e não tem itens em aberto. Um item que aparece em mais de um ADR entra uma vez só, com todos os ADRs na coluna ADR.

## Para decidir primeiro

1. **D05-01**, configuração fora do repositório: sem ela, nenhum verificador bloqueia nada.
2. **D05-16**, sonda do vsock até o 9P: se conectar, o desenho da distro dos agentes muda.
3. **D05-05**, termo fora da árvore: um nome real chega ao `git log` público com saída 0.
4. **D05-04**, commits intermediários do PR: um termo posto e tirado chega à `main` pelo histórico.
5. **D05-06**, `.ai/memory/` como governança: hoje o agente reescreve sem assinatura a instrução que carrega em toda sessão.
6. **D05-27**, lints do D01: sem eles, o primeiro Go do D06 nasce fora da regra.
7. **D05-28**, fechar a árvore de `internal/`: hoje um subpacote novo entra sem ADR e sem achado do gate.
8. **D05-39**, máscara do `Secret`: o tipo nasce no D06, e `%v` imprime o segredo se a máscara não existir.

## Antes de ligar o ruleset

| # | ADR | Decisão | Recomendação | Custo e risco |
|---|---|---|---|---|
| D05-01 | [0017](../../docs/adr/0017-governanca-protegida.md) | Fazer a configuração fora do repositório: `.github/allowed_signers` com a chave principal e a de reserva, ruleset da `main` com os checks `governance-verifier`, `terms-verifier` e `gate`, só merge commit, origem dos checks fixada no app do GitHub Actions. | Sem recomendação. O ADR lista os itens como condição para o verificador bloquear. | Só o operador muda; sem isso o verificador roda, mas não bloqueia, e todo PR de governança sai `allowed-signers-ausente`. |
| D05-02 | [0017](../../docs/adr/0017-governanca-protegida.md) | Exigir branch atualizada ou usar fila de merge. | Branch atualizada. | A fila pede mudar `governance.yml` e `ci.yml` para escutar `merge_group`; sem isso os checks ficam pendentes. |
| D05-03 | [0016](../../docs/adr/0016-termos-proibidos.md) | Como barrar termo num push direto na `main`, que pula o `check-terms` da CI. | O ruleset exige PR para a `main`, sem bypass. | Sem código, mas depende de configuração que só o operador muda; o job no push acusaria depois do termo ficar público. |
| D05-04 | [0016](../../docs/adr/0016-termos-proibidos.md) | Conferir os commits intermediários do PR, além da árvore do head. | O `terms-verifier` confere a árvore de cada commit de `base..head`. | Tempo de CI proporcional ao PR; confiar só no `pre-push` falha num push sem hooks. |
| D05-05 | [0016](../../docs/adr/0016-termos-proibidos.md) | Conferir termos na mensagem de commit, na mensagem de tag anotada e no nome da ref. | Conferir os três no `pre-push` e no `terms-verifier`, com a mesma saída sem termo. | Um passo a mais em cada; falso positivo em mensagem se corrige com `commit --amend`. |
| D05-06 | [0017](../../docs/adr/0017-governanca-protegida.md) | Tornar `.ai/memory/` caminho de governança. | Incluir a pasta inteira. | Uma aprovação assinada por atualização de status; incluir só dois arquivos deixa passar um tópico novo. |
| D05-07 | [0017](../../docs/adr/0017-governanca-protegida.md) | Como tratar `# shellcheck disable=` justificado, que hoje sempre pede ADR novo. | Lista de códigos permitidos em `scripts/governance/`, com motivo na mesma linha, começando só com `SC2329`. | Manter a lista; um código da lista pode esconder outra coisa. |
| D05-08 | [0017](../../docs/adr/0017-governanca-protegida.md) | Aceitar os falsos positivos do R4 (`needs: [` em várias linhas e `name:` com `\` em aspas duplas). | Aceitar; o autor reescreve a linha. | Pequeno atrito ao autor; ensinar o leitor amplia a superfície de desvio. |
| D05-09 | [0017](../../docs/adr/0017-governanca-protegida.md) | Exigir que o head de aprovação seja vazio (árvore igual à do pai). | Manter como está, com o fluxo de `commit-tree -S` do `docs/signing.md`. | Sem custo; o operador pode assinar sem querer um commit com conteúdo. |
| D05-10 | [0017](../../docs/adr/0017-governanca-protegida.md) | Divergência: o R4 reserva dois nomes de check, e o escopo fala de um. | Manter o código; o escopo passa a dizer "os nomes". | Só texto do escopo; um nome só deixaria o `terms-verifier` sem proteção. |
| D05-11 | [0017](../../docs/adr/0017-governanca-protegida.md) | Divergência: o código protege `scripts/` inteiro e pastas de agente em qualquer nível, mais do que o escopo diz. | Manter o código. | Toda mudança em `scripts/` pede assinatura; uma lista estreita deixaria passar o script novo do gate. |
| D05-12 | [0017](../../docs/adr/0017-governanca-protegida.md) | Divergência: o R5 pega `go.mod`/`go.work` em qualquer pasta e `.go` novo fora de `internal/` e `cmd/`. | Manter o código. | Mais ADRs; sem isso, módulo aninhado foge das regras de dependência. |
| D05-13 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Guardar e conferir o SHA-256 do `ssh-keygen.exe` instalado. | Guardar no `.versions` e conferir a cada assinatura. | Uma linha e um hash por assinatura; o risco de não fazer é baixo, pois trocar o binário pede administrador. |
| D05-14 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Trocar a versão do OpenSSH pede ADR novo? | Não; basta mudar o `.versions`, que já pede aprovação assinada. | A tabela do ADR envelhece; uma troca de versão passa sem revisão de desenho. |
| D05-15 | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) | Divergência: o escopo diz `commit -S --allow-empty`, e o código usa `commit-tree -S`. | Manter o código e o doc; o escopo passa a citar o `commit-tree`. | Só texto do escopo; o `commit-tree` evita rodar hook ou arquivo do PR. |
| D05-16 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Provar que a distro dos agentes não alcança, pelo vsock, o servidor 9P do Windows. | Provar antes do ruleset, com uma sonda no `verify.sh`; se conectar, o desenho muda (por exemplo, outra VM). | Uma sonda a escrever; se a falha existir, os agentes leem arquivos do operador. |
| D05-17 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | O que fazer com os outros itens não provados: leitura direta, rede local, NAT, OSC 52 e primeira abertura do Ubuntu. | Registrar como limite aceito, por exporem menos. | Sem custo agora; cada um fica como exposição conhecida e não medida. |
| D05-18 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Onde o `verify.sh` procura `wsl.exe` e `cmd.exe`. | Na união do `PATH` de quem chamou com os diretórios fixos do sistema; `PATH` vazio conta como só os fixos. | Poucas linhas e um teste; hoje o item sai `ok` fora da invocação documentada. |
| D05-19 | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | Fixar a imagem do runner do job `gate`, hoje `ubuntu-latest`. | Fixar `ubuntu-24.04` no `ci.yml`. | Uma linha; sem isso, a CI muda de resultado sem commit. |
| D05-20 | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | Validar a declaração inteira do `tools.sh` antes de criar pastas ou baixar. | Validar logo depois de ler o arquivo. | Poucas linhas e um teste; hoje há download inútil e pastas criadas à toa. |
| D05-21 | [0015](../../docs/adr/0015-limites-e-cobertura.md) | Medir os programas `.awk` do gate. | Medir só o tamanho do arquivo (≤ 400). | Uma extensão a mais no `check-limits.sh`; fora disso, o awk cresce sem teto. |
| D05-22 | [0005](../../docs/adr/0005-hooks-como-processo.md), [0015](../../docs/adr/0015-limites-e-cobertura.md) | Como fechar a brecha do arquivo shell sem `.sh` (ou com `.SH`), que escapa do teto ou do shellcheck. | 0015: medir pelo mesmo critério de shebang do shellcheck. 0005: em `catalog/` e `packs/`, exigir `.sh` minúsculo quando o primeiro hook entrar. | Uma regra a mais no verificador; hoje `scripts/hooks/pre-push` fica sem teto. |
| D05-23 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | Estender a conferência de modos às subpastas de `scripts/`. | `scripts/agent-distro/*.sh` em 100755 e o resto das subpastas em 100644. | Poucas linhas no teste; sem isso, um auxiliar pode virar executável. |
| D05-24 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | O que fazer com `*_test.sh` em subpasta, que o gate não roda. | O gate recusa `*_test.sh` em subpasta. | Um passo curto; hoje o teste some sem aviso. |
| D05-25 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | Nome das bibliotecas de teste das subpastas, fora do padrão `*_testlib.sh`. | Aceitar os dois nomes atuais. | Sem custo; renomear mexe em oito testes. |
| D05-26 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) | `check-governance.sh` sem `governance/` sai 1, não 2. | Conferir as bibliotecas antes do `source` e sair 2. | Poucas linhas num cartão do 0017; hoje a mensagem engana, mas a falha é fechada. |

## Antes do D06 (esqueleto)

| # | ADR | Decisão | Recomendação | Custo e risco |
|---|---|---|---|---|
| D05-27 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md), [0003](../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md), [0004](../../docs/adr/0004-tipo-secret.md), [0008](../../docs/adr/0008-estado-do-host.md), [0009](../../docs/adr/0009-contrato-de-plataforma.md), [0012](../../docs/adr/0012-estrategia-de-testes.md), [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) | Quando e como entram os lints do D01 que faltam: AP-2, AP-5, AP-14, motor atrás de `tee`, plataforma, caminho absoluto, segredo, assert de texto e as regras portadas (sem `eval`, sem `grep -q` em pipe, sem caminho de outro repositório). | Um cartão de gate próprio, com fixtures negativas, junto com o D06. Segredo por analisador próprio, que recusa `Secret` em `fmt`, `log`, `slog` e `errors` (não `forbidigo`). Plataforma e caminho absoluto recusados fora de `internal/platform/`. | Um cartão a mais no M0 e um analisador a manter; esperar faz o código nascer fora da regra. |
| D05-28 | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md), [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) | Fechar a árvore de `internal/`: subpacote novo passa a pedir ADR. | Fechar: cada linha do `gate-packages.txt` vira pacote exato, e a lista nomeia os dez providers, os três adaptadores e `ui/cli`. | Um ADR e uma linha por subpacote; manter deixa um provider sem tipo entrar sem achado. |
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
| D05-39 | [0004](../../docs/adr/0004-tipo-secret.md) | Mecanismo da máscara do `Secret` sem `String()`. | `fmt.Formatter` e `slog.LogValuer` com máscara fixa, `MarshalJSON`/`MarshalText` falhando e o valor lido só por um método de nome único. | Pouco código; contar só com o lint deixa `%v` imprimir o segredo. |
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
| D05-82 | [0019](../../docs/adr/0019-distro-dos-agentes.md) | Suítes que pedem `unshare -r` num host sem user namespace livre. | Manter a falha e garantir o ambiente no host da CI, definido com as opções do D04. | Configurar o runner; marcar como 2 deixa a prova da sonda nunca rodar. |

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
| Antes de ligar o ruleset | 26 |
| Antes do D06 (esqueleto) | 17 |
| Antes do M1 | 36 |
| Dependem do D04 | 3 |
| Podem esperar o marco que usa (M2+) | 7 |
| **Total** | **89** |
