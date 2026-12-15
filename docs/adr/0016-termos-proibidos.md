# 0016. Termos proibidos

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governança protegida (AP-9), Riscos, Marcos M0 D02, prova A6; decisões do operador: n.º 1 e 22)

## Contexto

O repositório é público, e o time trabalha ao lado de repositórios privados da organização. Os dois primeiros commits vazaram nomes reais. O operador decidiu não reescrever o histórico (decisão 22): a árvore atual foi neutralizada, e uma checagem impede o próximo vazamento. A lista do que não pode entrar é, ela mesma, sensível, então não pode morar no repositório nem aparecer em saída de CI.

Este ADR registra, depois do fato, o que `scripts/check-terms.sh`, os hooks e o job `terms-verifier` já fazem.

## Decisão

**A lista mora fora do repositório.** O `check-terms.sh` a lê, nesta ordem:
1. a variável `FORBIDDEN_TERMS`, quando não está vazia (na CI, o segredo de Actions de mesmo nome);
2. o arquivo apontado por `DEVSTACK_FORBIDDEN_TERMS`;
3. o arquivo padrão `~/.config/devstack-dev/forbidden-terms.txt`, que o cofre pessoal do operador replica.

Um termo por linha; BOM, CR e espaços das pontas saem; linha vazia e linha que começa com `#` são ignoradas.

**Falha fechada.** Sem lista, lista ilegível ou lista sem nenhum termo válido, o verificador sai 2 e diz só a fonte ("variável `FORBIDDEN_TERMS`", "arquivo de `DEVSTACK_FORBIDDEN_TERMS`" ou o arquivo padrão), nunca o valor. Qualquer falha que não seja "termo encontrado" sai 2: `git ls-files` ou `git cat-file` que falha, índice corrompido, modo git inesperado, `mktemp` que falha, erro de escrita, pipe sem leitor.

**O que confere.** Cada entrada do índice do git (`git ls-files -s`), não a árvore de trabalho:
- o caminho e o conteúdo do blob, por texto fixo, sem caixa (`grep -F -i`), com `LC_ALL=C.UTF-8` para a caixa de letras acentuadas;
- arquivo binário também;
- symlink pelo texto do link, sem seguir o alvo;
- submódulo só pelo caminho.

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
| `pre-push` | a árvore de cada commit novo do push (monta um índice temporário com `git read-tree` e roda o `check-terms`) e depois o gate inteiro; sai com o pior código |
| CI, job `terms-verifier` | pelo `pull_request_target`, o `check-terms.sh` da `main` sobre o checkout do SHA do head do PR, com o segredo `FORBIDDEN_TERMS`; o conteúdo do PR nunca é executado |
| CI, job `gate` | não confere: o `--ci` pula o `check-terms` (ADR 0014) |

**O que o `pre-push` chama de "novo".** Para cada ref do push:
- com o SHA remoto conhecido no clone, os commits de `<sha local>` que não estão em `<sha remoto>`;
- sem ele (ref nova, ou o destino andou), os commits que não estão em `refs/remotes/<remoto>/*` do remoto do push. As refs de outro remoto não contam;
- num push por URL, todo commit alcançável.

Tag anotada de commit é conferida pelo commit. Blob, árvore ou tag de árvore numa ref não têm commit para conferir: o push é recusado com saída 1, e a mensagem diz a ref e o tipo.

## Como é verificado

- `scripts/check-terms_test.sh`: sem lista e lista vazia saem 2, a variável vence o arquivo, caixa diferente, binário, termo no nome, symlink, submódulo, locale, BOM e CR, `TMPDIR` inválido sai 2 e termina limpo, nenhum termo da suíte é literal em arquivo versionado.
- `scripts/check-terms_leak_test.sh`: nada de termo no argv, na saída (nem em pedaço), no `xtrace` e no stderr do git; falha de escrita e pipe sem leitor saem 2.
- `scripts/hooks-terms_test.sh`: o `pre-commit` recusa o termo que entra por `commit -a`, `-- <caminho>` e `-i`, também numa worktree ligada; o `pre-push` recusa o termo no histórico corrigido por cima, confere só o que o destino não tem, não exclui os commits de outro remoto, confere tudo num push por URL, recusa blob, árvore e tag de árvore e confere tag anotada pelo commit.
- A prova A6 é este conjunto: passa no repositório público e falha com um termo plantado, sem imprimir o termo.

## Consequências

- O que é garantido:
  - com os hooks instalados, o `pre-commit` recusa o termo na árvore do commit, e o `pre-push` recusa o termo na árvore de cada commit que o destino não tem, segundo as refs de rastreio locais (que podem estar velhas: limite abaixo);
  - num PR, o `terms-verifier` recusa o termo na árvore do head.
- O que não é garantido: um termo posto e tirado dentro do PR chega à `main` pelo histórico do merge commit, porque o `terms-verifier` não confere os commits intermediários (item 3 de "Em aberto"). Mensagens e nomes de ref também ficam de fora (item 1).
- Quem não tem a lista não consegue rodar o gate completo: o `check-terms` sai 2. É de propósito.
- As refs de rastreio são locais e podem estar velhas (depois de um `remote set-url`, ou quando o destino apagou a branch e não houve `fetch --prune`). Aí um commit que o destino já não tem não é conferido pelo `pre-push`.
- O termo é casado como texto, sem fronteira de palavra: um termo curto pode acusar palavra comum, e a correção é na lista.

## Alternativas descartadas

- **Lista no repositório, cifrada ou com hash.** O hash não serve a `grep` por substring sem caixa, e a lista cifrada pede a chave na CI do mesmo jeito.
- **Redigir o termo na saída (trocar por `***`).** Ainda vaza tamanho e posição; a saída só diz caminho e linha.
- **Conferir na CI só pelo job `gate`.** O job roda código do PR e não pode receber o segredo.
- **Reescrever o histórico.** Decisão 22 do operador: o que vazou fica, e a checagem impede o próximo.

## Em aberto

1. **Termo fora da árvore.** O termo na mensagem de commit, na mensagem de tag anotada ou no nome da ref chega ao remoto com saída 0: o `pre-push` e o `terms-verifier` só leem árvores.
   - Opção A, conferir também essas três coisas no `pre-push` e no `terms-verifier`, com a mesma saída sem termo (recomendada): custa um passo a mais em cada; o risco é falso positivo em mensagem, corrigido com `commit --amend`.
   - Opção B, aceitar o limite: sem custo; o risco é um nome real no `git log` público.
2. **Push direto na `main`.** O `ci.yml` roda no `push` da `main` com `--ci`, que pula o `check-terms`, e o `governance.yml` só roda em PR. Um push direto só passa pelo `pre-push` local.
   - Opção A, o ruleset exige PR para a `main`, sem bypass (recomendada): sem código; depende da configuração fora do repositório, que só o operador muda.
   - Opção B, um job de termos no `push` da `main`, com o segredo (o código é o da própria `main`): acusa depois do fato, quando o termo já está público.
3. **Commits intermediários do PR.** O `terms-verifier` confere só a árvore do head. Como o merge é por merge commit, um termo posto e tirado dentro do PR chega à `main` pelo histórico.
   - Opção A, o `terms-verifier` confere a árvore de cada commit de `base..head` (recomendada): custa tempo de CI proporcional ao PR.
   - Opção B, confiar no `pre-push` local: sem custo; o risco é o push feito sem os hooks.
