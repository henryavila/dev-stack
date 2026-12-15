# 0016. Termos proibidos

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governança protegida (AP-9), Riscos, Marcos M0 D02, prova A6; decisões do operador: n.º 1 e 22)

## Contexto

O repositório é público, e o time trabalha ao lado de repositórios privados da organização. Os dois primeiros commits vazaram nomes reais. O operador decidiu não reescrever o histórico (decisão 22): a árvore atual foi neutralizada, e uma checagem impede o próximo vazamento. A lista do que não pode entrar é, ela mesma, sensível, então não pode morar no repositório nem aparecer em saída de CI.

Este ADR registra, depois do fato, o que `scripts/check-terms.sh`, os hooks e o job `terms-verifier` já fazem, e as decisões D05-04 e D05-05 do operador, já implementadas.

## Decisão

**A lista mora fora do repositório.** O `check-terms.sh` a lê, nesta ordem:
1. a variável `FORBIDDEN_TERMS`, quando não está vazia (na CI, o segredo de Actions de mesmo nome);
2. o arquivo apontado por `DEVSTACK_FORBIDDEN_TERMS`;
3. o arquivo padrão `~/.config/devstack-dev/forbidden-terms.txt`, que o cofre pessoal do operador replica.

Um termo por linha; BOM, CR e espaços das pontas saem; linha vazia e linha que começa com `#` são ignoradas.

**Falha fechada.** Sem lista, lista ilegível ou lista sem nenhum termo válido, o verificador sai 2 e diz só a fonte ("variável `FORBIDDEN_TERMS`", "arquivo de `DEVSTACK_FORBIDDEN_TERMS`" ou o arquivo padrão), nunca o valor. Qualquer falha que não seja "termo encontrado" sai 2: `git ls-files` ou `git cat-file` que falha, índice corrompido, modo git inesperado, `mktemp` que falha, erro de escrita, pipe sem leitor.

**O que confere.** Sem argumento, cada entrada do índice do git (`git ls-files -s`), não a árvore de trabalho:
- o caminho e o conteúdo do blob, por texto fixo, sem caixa (`grep -F -i`), com `LC_ALL=C.UTF-8` para a caixa de letras acentuadas;
- arquivo binário também;
- symlink pelo texto do link, sem seguir o alvo;
- submódulo só pelo caminho.

**Modo `--objects`.** Lê do stdin um registro por linha e confere o que o git leva ao remoto, fora do índice:

| Registro | O que confere | Saída de um achado |
|---|---|---|
| `commit <sha>` | caminho e conteúdo de cada entrada da árvore (`git ls-tree -r`), com as mesmas regras do índice, e a mensagem (o texto depois do cabeçalho) | `commit <curto>: caminho:linha: termo proibido`, `commit <curto>: caminho oculto (entrada N de git ls-tree): ...` ou `commit <curto>: mensagem:linha: termo proibido` |
| `tag <sha>` | a mensagem de cada tag anotada da cadeia (tag de tag); o commit do fim vem em registro próprio | `tag <curto>: mensagem:linha: termo proibido` |
| `ref <nome>` | o nome da ref, que vai ao `grep` pelo stdin | `nome de ref oculto (registro N): nome contém termo proibido` |
| `range <base> <head>` | cada commit de `base..head` (`git rev-list`), como `commit` | a de `commit` |

Só sha em hexadecimal vai ao argv do `git`; um valor que não é sha, um objeto ausente ou do tipo errado, um registro de tipo desconhecido ou sem valor saem 2, e a mensagem diz só a posição do registro, nunca o valor. Um commit que aparece em vários registros é conferido uma vez, e um blob repetido entre commits é lido uma vez.

**A saída nunca mostra o termo.**
- Conteúdo: `caminho:linha: termo proibido`.
- Caminho com termo: `caminho oculto (entrada N de git ls-files): caminho contém termo proibido`, sem nenhum pedaço do caminho.
- O total vai para o stderr. Caractere de controle no caminho sai como `?`.
- O termo e o caminho do repositório nunca vão para o argv de um comando; o `xtrace` é desligado; o stderr do `git` e do `mktemp` não passa cru.

Códigos: 0 sem ocorrência, 1 com ocorrência, 2 incompleto.

**Onde roda.**

| Momento | O que confere |
|---|---|
| `pre-commit` | o gate passa ao `check-terms` o índice que vira o commit (`DEVSTACK_HOOK_INDEX`), também em `commit -a`, `commit -- <caminho>` e `commit -i` |
| `pre-push` | o `check-terms --objects` sobre o que o push leva: o nome de cada ref remota (`ref`), cada tag anotada empurrada (`tag`) e a árvore e a mensagem de cada commit novo (`commit`); depois o gate inteiro; sai com o pior código |
| CI, job `terms-verifier` | pelo `pull_request_target`, o `check-terms.sh --objects` da `main` no checkout do PR, com o segredo `FORBIDDEN_TERMS`: `range <base> <head>` do evento (a árvore e a mensagem de cada commit do PR, D05-04) e `ref <head.ref>` (o nome da branch do head, D05-05). O nome sai do arquivo do evento por `jq` direto para o stdin, sem passar pelo `env` do passo, que o log mostra. O conteúdo do PR é lido pelo `git` e nunca é executado |
| CI, job `gate` | não confere: o `--ci` pula o `check-terms` (ADR 0014) |

**O que o `pre-push` chama de "novo".** Para cada ref do push:
- com o SHA remoto conhecido no clone, os commits de `<sha local>` que não estão em `<sha remoto>`;
- sem ele (ref nova, ou o destino andou), os commits que não estão em `refs/remotes/<remoto>/*` do remoto do push. As refs de outro remoto não contam;
- num push por URL, todo commit alcançável.

Tag anotada de commit tem a mensagem conferida, e o commit dela segue a regra acima. Uma remoção de ref não leva nada e não é conferida. Blob, árvore ou tag de árvore numa ref não têm commit para conferir: o push é recusado com saída 1, e a mensagem diz o objeto e o tipo, não a ref (o nome pode conter o termo).

**Implementado** (cartão "terms-verifier e pre-push"):
- **Commits intermediários do PR** (decidido pelo operador em 2026-12-15, D05-04): o `terms-verifier` confere a árvore de cada commit de `base..head` do PR, não só a do head.
- **Termo fora da árvore** (decidido pelo operador em 2026-12-15, D05-05): o `pre-push` e o `terms-verifier` conferem também a mensagem de commit, a mensagem de tag anotada e o nome da ref, com a mesma saída sem termo. No PR, a ref é a branch do head; tag não há.

## Como é verificado

- `scripts/check-terms_test.sh`: sem lista e lista vazia saem 2, a variável vence o arquivo, caixa diferente, binário, termo no nome, symlink, submódulo, locale, BOM e CR, `TMPDIR` inválido sai 2 e termina limpo, nenhum termo da suíte é literal em arquivo versionado.
- `scripts/check-terms_leak_test.sh`: nada de termo no argv, na saída (nem em pedaço), no `xtrace` e no stderr do git; falha de escrita e pipe sem leitor saem 2.
- `scripts/hooks-terms_test.sh`: o `pre-commit` recusa o termo que entra por `commit -a`, `-- <caminho>` e `-i`, também numa worktree ligada; o `pre-push` recusa o termo no histórico corrigido por cima, confere só o que o destino não tem, não exclui os commits de outro remoto, confere tudo num push por URL, recusa blob, árvore e tag de árvore, confere tag anotada pelo commit e recusa o termo só na mensagem de commit (com outra caixa), só no nome da ref e só na mensagem de tag anotada.
- `scripts/check-terms-pr_test.sh`: roda o passo do `terms-verifier` lido do próprio `governance.yml`, com `verifier/` e `pr/` como no workflow. Sai 1 com o termo posto e tirado dentro do PR (no conteúdo e no caminho), só na mensagem, só no nome da branch e com outra caixa; sai 0 no PR limpo; sai 2 com base ausente e falha sem `head.ref` no evento. No `--objects` direto: termo só na mensagem de tag anotada (também numa tag de tag) e registro malformado saem 1 e 2, sem o valor na saída.
- A prova A6 é este conjunto: passa no repositório público e falha com um termo plantado, sem imprimir o termo.

## Consequências

- O que é garantido:
  - com os hooks instalados, o `pre-commit` recusa o termo na árvore do commit, e o `pre-push` recusa o termo na árvore de cada commit que o destino não tem, segundo as refs de rastreio locais (que podem estar velhas: limite abaixo);
  - o `pre-push` recusa também o termo na mensagem de cada um desses commits, na mensagem de cada tag anotada empurrada e no nome de cada ref remota;
  - num PR, o `terms-verifier` recusa o termo na árvore e na mensagem de cada commit de `base..head` e no nome da branch do head.
- Custo: o tempo do `terms-verifier` cresce com o número de commits do PR (uma listagem da árvore e uma leitura da mensagem por commit; cada blob é lido uma vez). Um falso positivo numa mensagem se corrige com `commit --amend` ou `rebase`; num nome de ref, renomeando a branch.
- O que continua fora:
  - push direto na `main` (D05-03, em aberto abaixo): não passa pelo `terms-verifier`;
  - a identidade de autor, de quem faz o commit e de quem assina a tag, o nome interno da tag (cabeçalho `tag`) e a assinatura do commit (cabeçalho `gpgsig`) não são conferidos; o título e a descrição do PR, que o GitHub põe na mensagem do merge commit, também não.
- Quem não tem a lista não consegue rodar o gate completo: o `check-terms` sai 2. É de propósito.
- As refs de rastreio são locais e podem estar velhas (depois de um `remote set-url`, ou quando o destino apagou a branch e não houve `fetch --prune`). Aí um commit que o destino já não tem não é conferido pelo `pre-push`.
- O termo é casado como texto, sem fronteira de palavra: um termo curto pode acusar palavra comum, e a correção é na lista.

## Alternativas descartadas

- **Lista no repositório, cifrada ou com hash.** O hash não serve a `grep` por substring sem caixa, e a lista cifrada pede a chave na CI do mesmo jeito.
- **Redigir o termo na saída (trocar por `***`).** Ainda vaza tamanho e posição; a saída só diz caminho e linha.
- **Conferir na CI só pelo job `gate`.** O job roda código do PR e não pode receber o segredo.
- **Reescrever o histórico.** Decisão 22 do operador: o que vazou fica, e a checagem impede o próximo.
- **Confiar no `pre-push` local para os commits intermediários** (D05-04): um push feito sem os hooks passa.
- **Aceitar termo na mensagem de commit, na de tag ou no nome da ref** (D05-05): um nome real chegaria ao `git log` público.

## Em aberto

1. **Push direto na `main`.** O `ci.yml` roda no `push` da `main` com `--ci`, que pula o `check-terms`, e o `governance.yml` só roda em PR. Um push direto só passa pelo `pre-push` local.
   - Opção A, o ruleset exige PR para a `main`, sem bypass (recomendada): sem código; depende da configuração fora do repositório, que só o operador muda.
   - Opção B, um job de termos no `push` da `main`, com o segredo (o código é o da própria `main`): acusa depois do fato, quando o termo já está público.
