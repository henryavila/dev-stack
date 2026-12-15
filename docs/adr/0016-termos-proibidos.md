# 0016. Termos proibidos

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governança protegida (AP-9), Riscos, Marcos M0 D02, prova A6; decisões do operador: n.º 1 e 22)

## Contexto

O repositório é público, e o time trabalha ao lado de repositórios privados da organização. Os dois primeiros commits vazaram nomes reais. O operador decidiu não reescrever o histórico (decisão 22): a árvore atual foi neutralizada, e uma checagem impede o próximo vazamento. A lista do que não pode entrar é, ela mesma, sensível, então não pode morar no repositório nem aparecer em saída de CI.

Este ADR registra, depois do fato, o que `scripts/check-terms.sh`, os hooks e o job `terms-verifier` já fazem, e as decisões D05-04 e D05-05 do operador, já implementadas, com a extensão que o HARD GATE do repositório público pede (cabeçalhos do commit e da tag, título e descrição do PR).

## Decisão

**A lista mora fora do repositório.** O `check-terms.sh` a lê, nesta ordem:
1. a variável `FORBIDDEN_TERMS`, quando não está vazia (na CI, o segredo de Actions de mesmo nome);
2. o arquivo apontado por `DEVSTACK_FORBIDDEN_TERMS`;
3. o arquivo padrão `~/.config/devstack-dev/forbidden-terms.txt`, que o cofre pessoal do operador replica.

Um termo por linha; BOM, CR e espaços das pontas saem; linha vazia e linha que começa com `#` são ignoradas.

**Objetos de substituição desligados.** O `check-terms.sh` e o `pre-push` exportam `GIT_NO_REPLACE_OBJECTS=1`: um `git replace` ou um `git replace --graft` (refs `refs/replace/*`) não troca o blob nem o commit lidos e não tira um commit do histórico listado. O push leva os objetos reais, e é deles que se confere.

**Falha fechada.** Sem lista, lista ilegível ou lista sem nenhum termo válido, o verificador sai 2 e diz só a fonte ("variável `FORBIDDEN_TERMS`", "arquivo de `DEVSTACK_FORBIDDEN_TERMS`" ou o arquivo padrão), nunca o valor. Qualquer falha que não seja "termo encontrado" sai 2: `git ls-files` ou `git cat-file` que falha, índice corrompido, modo git inesperado, `mktemp` que falha, erro de escrita, pipe sem leitor.

**O que confere.** Sem argumento, cada entrada do índice do git (`git ls-files -s`), não a árvore de trabalho:
- o caminho e o conteúdo do blob, por texto fixo, sem caixa (`grep -F -i`), com `LC_ALL=C.UTF-8` para a caixa de letras acentuadas;
- arquivo binário também;
- symlink pelo texto do link, sem seguir o alvo;
- submódulo só pelo caminho.

**Modo `--objects`.** Mora na biblioteca `scripts/terms/objects.sh`, que o `check-terms.sh` carrega por `source` só nesse modo; a leitura da lista, a falha fechada, os temporários e a conferência de caminho e blob são os do `check-terms.sh`. Lê do stdin um registro por linha e confere o que o git leva ao remoto, fora do índice:

| Registro | O que confere | Saída de um achado |
|---|---|---|
| `commit <sha>` | caminho e conteúdo de cada entrada da árvore (`git ls-tree -r`), com as mesmas regras do índice; os cabeçalhos do objeto (autor, committer, `mergetag`, `gpgsig` com as linhas de continuação, cabeçalho extra), menos a linha que é exatamente `tree <sha>` ou `parent <sha>`; a mensagem | `commit <curto>: caminho:linha: termo proibido`, `commit <curto>: caminho oculto (entrada N de git ls-tree): ...`, `commit <curto> (cabeçalho):linha: termo proibido` ou `commit <curto> (mensagem):linha: termo proibido` |
| `tag <sha>` | os cabeçalhos (`type`, o nome interno `tag`, `tagger`) e a mensagem inteira de cada tag anotada da cadeia (tag de tag), com o bloco de assinatura do fim, menos a linha que é exatamente `object <sha>`; o commit do fim vem em registro próprio | `tag <curto> (cabeçalho):linha: ...` ou `tag <curto> (mensagem):linha: ...` |
| `ref <nome>` | o nome da ref, que vai ao `grep` pelo stdin | `nome de ref oculto (registro N): nome contém termo proibido` |
| `range <base> <head>` | cada commit de `base..head` (`git rev-list`), como `commit` | a de `commit` |
| `text` | o resto do stdin, como texto | `(texto):linha: termo proibido`, contando da linha seguinte ao registro |

O commit é lido pelo `git log --pretty=raw --encoding=UTF-8`, que converte para UTF-8 a mensagem e os cabeçalhos de um commit com cabeçalho `encoding` (um commit gravado em ISO-8859-1 é conferido contra a lista em UTF-8). A tag é lida crua: o git não grava `encoding` em tag. Um caminho da árvore vem depois de `<objeto>: `; o rótulo entre parênteses vem depois de `<objeto> `, sem os dois-pontos, e não se confunde com um arquivo chamado `(mensagem)`.

Só sha em hexadecimal vai ao argv do `git`; um valor que não é sha, um objeto ausente ou do tipo errado, um registro de tipo desconhecido ou sem valor saem 2, e a mensagem diz só a posição do registro, nunca o valor. Um commit que aparece em vários registros é conferido uma vez; um blob e um caminho repetidos entre commits são conferidos uma vez.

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
| `pre-push` | o `check-terms --objects` sobre o que o push leva: o nome de cada ref remota (`ref`), cada tag anotada empurrada (`tag`) e a árvore, os cabeçalhos e a mensagem de cada commit novo (`commit`); depois o gate inteiro; sai com o pior código. A primeira linha do hook é `set +xv`: um `xtrace` herdado pelo `SHELLOPTS` mostraria o nome da ref |
| CI, job `terms-verifier` | pelo `pull_request_target`, o `check-terms.sh --objects` da `main` no checkout do PR, com o segredo `FORBIDDEN_TERMS`: `range <base> <head>` do evento (árvore, cabeçalhos e mensagem de cada commit do PR, D05-04), `ref <head.ref>` (o nome da branch do head, D05-05) e `text` com o título (linha 1) e a descrição (linhas seguintes; nula vira vazia) do PR, que o GitHub põe na mensagem do merge commit. O nome, o título e a descrição saem do arquivo do evento por `jq` direto para o stdin. A branch já é pública; não passar pelo `env` do passo é só para não repetir o nome no log. Evento sem `head.ref` ou sem título faz o passo falhar. O workflow roda também em `edited`, quando o título ou a descrição mudam. O conteúdo do PR é lido pelo `git` e nunca é executado |
| CI, job `gate` | não confere: o `--ci` pula o `check-terms` (ADR 0014) |

**O que o `pre-push` chama de "novo".** Para cada ref do push:
- com o SHA remoto conhecido no clone, os commits de `<sha local>` que não estão em `<sha remoto>`;
- sem ele (ref nova, ou o destino andou), os commits que não estão em `refs/remotes/<remoto>/*` do remoto do push. As refs de outro remoto não contam;
- num push por URL, todo commit alcançável.

Tag anotada de commit tem os cabeçalhos e a mensagem conferidos, e o commit dela segue a regra acima. Uma remoção de ref não leva nada e não é conferida. Blob, árvore ou tag de árvore numa ref não têm commit para conferir: o push é recusado com saída 1, e a mensagem diz o objeto e o tipo, não a ref (o nome pode conter o termo).

**Implementado** (cartão "terms-verifier e pre-push"):
- **Commits intermediários do PR** (decidido pelo operador em 2026-12-15, D05-04): o `terms-verifier` confere a árvore de cada commit de `base..head` do PR, não só a do head.
- **Termo fora da árvore** (decidido pelo operador em 2026-12-15, D05-05): o `pre-push` e o `terms-verifier` conferem também a mensagem de commit, a mensagem de tag anotada e o nome da ref, com a mesma saída sem termo. No PR, a ref é a branch do head; tag não há.
- **Extensão pelo HARD GATE do repositório público** (nada da organização entra no repositório, `CLAUDE.md`), junto com a D05-05: os cabeçalhos do commit (autor e committer com nome e e-mail, `mergetag`, cabeçalho extra) e da tag (nome interno, `tagger`), a assinatura também (o `gpgsig` com as linhas de continuação e o bloco do fim da tag, porque um marcador falso esconderia texto livre) e, no PR, o título e a descrição, que chegam à `main` pela mensagem do merge commit. A extensão vem do HARD GATE de repositório público (ratificado pelo operador em 2026-12-15).

**Push direto na `main`** (decidido pelo operador em 2026-12-15, D05-03). O `ci.yml` roda no `push` da `main` com `--ci`, que pula o `check-terms`, e o `governance.yml` só roda em PR: um push direto só passa pelo `pre-push` local. O ruleset da `main` exige PR, sem bypass, e o push direto deixa de existir. É um campo do ruleset, no passo a passo do D05-01 ([ADR 0017](0017-governanca-protegida.md)), sem código. Consequência: quando o ruleset ligar, as levas fecham por PR, com a aprovação assinada do operador, e não mais por push direto da `main`. **Ainda não feito:** o ruleset não está ligado, e até lá o push direto só passa pelo `pre-push`.

## Como é verificado

- `scripts/check-terms_test.sh`: sem lista e lista vazia saem 2, a variável vence o arquivo, caixa diferente, binário, termo no nome, symlink, submódulo, locale, BOM e CR, `TMPDIR` inválido sai 2 e termina limpo, nenhum termo da suíte é literal em arquivo versionado, `git replace` não troca o blob lido.
- `scripts/check-terms_leak_test.sh`: nada de termo no argv, na saída (nem em pedaço), no `xtrace` e no stderr do git; falha de escrita e pipe sem leitor saem 2.
- `scripts/hooks-terms_test.sh`: o `pre-commit` recusa o termo que entra por `commit -a`, `-- <caminho>` e `-i`, também numa worktree ligada; o `pre-push` recusa o termo no histórico corrigido por cima, confere só o que o destino não tem, não exclui os commits de outro remoto, confere tudo num push por URL, recusa blob, árvore e tag de árvore, confere tag anotada pelo commit e recusa o termo só na mensagem de commit (com outra caixa), só no nome da ref e só na mensagem de tag anotada, também depois de um marcador falso de assinatura PGP ou SSH; com `SHELLOPTS=xtrace` não mostra o nome da ref; um `git replace --graft` que pula o commit com termo não o tira do push.
- `scripts/check-terms-pr_test.sh`: roda o passo do `terms-verifier` lido do próprio `governance.yml`, com `verifier/` e `pr/` como no workflow. Sai 1 com o termo posto e tirado dentro do PR (no conteúdo e no caminho), só na mensagem, só no nome da branch, com outra caixa, no título e na descrição do PR, e com um `git replace` ou um `--graft` que esconderia o commit com termo; sai 0 no PR limpo e com descrição nula ou vazia; sai 2 com base ausente e falha sem `head.ref` ou sem título no evento.
- `scripts/check-terms-objects_test.sh`: o `--objects` direto. Sai 1 com o termo só na mensagem de tag anotada (também numa tag de tag), no nome interno e no `tagger` da tag, numa mensagem em ISO-8859-1 com o termo acentuado, no e-mail do autor, num cabeçalho extra do commit, no `gpgsig` (na primeira linha e na de continuação), depois de um marcador falso de assinatura PGP ou SSH na tag, num cabeçalho extra `tree` ou `object` cujo valor não é só um sha (no commit, o termo depois de um sha), no blob de um caminho que um commit anterior já conferiu limpo (o cache de caminho não pula o blob) e numa mensagem lida com `i18n.logOutputEncoding=ISO-8859-1` na configuração global; um arquivo `(mensagem)` sai numa linha diferente da mensagem; registro malformado sai 2 sem o valor; só sha vai ao argv do `git` e dos outros comandos.
- A prova A6 é este conjunto: passa no repositório público e falha com um termo plantado, sem imprimir o termo.

## Consequências

- O que é garantido:
  - com os hooks instalados, o `pre-commit` recusa o termo na árvore do commit, e o `pre-push` recusa o termo na árvore de cada commit que o destino não tem, segundo as refs de rastreio locais (que podem estar velhas: limite abaixo);
  - o `pre-push` recusa também o termo na mensagem de cada um desses commits, na mensagem de cada tag anotada empurrada e no nome de cada ref remota;
  - num PR, o `terms-verifier` recusa o termo na árvore e na mensagem de cada commit de `base..head` e no nome da branch do head;
  - no `pre-push` e no `terms-verifier`, os cabeçalhos de cada commit (autor, committer, `mergetag`, `gpgsig`, cabeçalho extra) e de cada tag anotada (nome interno, `tagger`), com a assinatura, também são conferidos; no PR, o título e a descrição também. Essa extensão vem do HARD GATE de repositório público (ratificado pelo operador em 2026-12-15).
- Custo: o tempo do `--objects` cresce com o número de commits. Por commit, um `git ls-tree`, um `git log` e um `awk`; por caminho distinto, um `grep`; por blob distinto, um `git cat-file` e um `grep`. O `pre-push` de um push por URL e o de uma branch nova sem refs de rastreio varrem o histórico inteiro: os 297 commits deste repositório levam cerca de 10 s (antes do cache por caminho, cerca de 32 s). Um PR comum tem poucos commits. A assinatura também é conferida: o base64 não tem `-` nem acento, e um termo de 8 ou mais caracteres casa com ele por acaso com probabilidade desprezível; um termo curto (3 ou 4 letras) ou uma palavra da armadura (`ssh`, `begin`, `signature`) casa por acaso, e o mesmo vale para conteúdo em base64, como o `go.sum`. Se acontecer, o remédio é assinar de novo ou ajustar a lista. Um falso positivo numa mensagem se corrige com `commit --amend` ou `rebase`; num nome de ref, renomeando a branch; no título ou na descrição, editando o PR.
- O que continua fora:
  - até o ruleset ligar, push direto na `main`: não passa pelo `terms-verifier` (D05-03, na Decisão);
  - uma tag ou um commit sem cabeçalho `encoding` gravado em outra codificação: o git não converte, e o texto é conferido como está;
  - o que o GitHub acrescenta à mensagem do merge commit além do título, da descrição e do nome da branch (o número do PR e o dono da branch).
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
- **Conferir o objeto do commit cru (`git cat-file`).** Lê a mensagem sem converter o `encoding`: o termo acentuado de um commit em ISO-8859-1 passaria.
- **Rótulo `mensagem:` como um caminho.** Um arquivo chamado `mensagem` daria a mesma linha.
- **Job de termos no `push` da `main`, com o segredo** (D05-03): o código seria o da própria `main`, mas o job acusaria depois do fato, com o termo já público.

## Em aberto

Nenhum item. O único que havia (D05-03, push direto na `main`) foi decidido pelo operador em 2026-12-15 e está na Decisão. O aceite deste ADR é do operador.
