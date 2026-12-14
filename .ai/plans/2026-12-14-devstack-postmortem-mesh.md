# Post-mortem do mesh e risco de repetição no devstack

Data: 2026-12-14. Fonte: duas auditorias só de leitura do histórico git: mesh-workstation (706 commits), <repo-pessoal> (794) e `machine/` do App-A (246 commits, 12-09 a 12-14). Os números vêm de `git log --numstat`, `git archive | wc -l` e grep. Relatórios completos em `.ai/research/2026-12-14-devstack/` (06 e 07).

## 1. O que aconteceu com o mesh, em números

**Tamanho**
- O mesh-workstation saiu de 3,5k linhas (04-19) para 92,7k no pico (11-09). Hoje tem 75,1k, 21 vezes o primeiro dia.
- Esforço: 78% dos commits ficaram nas primeiras 10 semanas. Depois a atividade caiu de 208 commits/mês para 21 e então para 1.

**Código jogado fora**
- **37% de todas as linhas escritas não existem mais.**
- PHP: 100 commits, 6,9k linhas, tudo apagado. Valet, web stack, linguagens, bancos e TUIOS seguiram o mesmo caminho.
- Um único commit (`e391bd0`) apagou 19,5k linhas.

**Correções**
- 46% dos commits são `fix:`.
- 62 arquivos foram corrigidos 3 ou mais vezes dentro de 7 dias.
- 24% das correções caíram em código que depois foi apagado.

**Documentação e IA**
- No <repo-pessoal>, 74% dos commits mexem só em docs, memória ou planos. O `PROJECT_STATUS.md` chegou a 1.428 linhas.
- 31% dos commits do mesh-workstation têm coautoria de IA, concentrados em rajadas: 54 commits em 04-22, 38 em 05-19.

**Prova real**
- O primeiro teste e2e numa máquina real chegou no commit 655 de 706.
- O Mac era alvo principal e nunca teve runner de CI. 47 correções citam o Mac.

## 2. Causas, em ordem de peso

1. **Escopo sem governo.** O SPEC do primeiro dia dizia que o antecessor tinha morrido de "Node + Ink + React + 94KB de bash monolítico" e listava não-objetivos: sem gestão de frota, sem mise, bash legível. O mesh entregou exatamente isso:
   - um menu Ink/React/TS;
   - `mesh run` entre máquinas, Syncthing, TUIOS;
   - stacks completas de PHP, banco e web.

   O SPEC foi editado 14 vezes em 706 commits, e os não-objetivos continuam lá, letra por letra.
2. **Arquitetura remendada três vezes, sempre depois das funcionalidades.**

   | Versão | Quando chegou | O que trouxe |
   |---|---|---|
   | engine + drivers | commit 201 | 22,6k linhas |
   | manifest YAML + parser | commit 354 | 41,6k linhas |
   | contrato de perfis | 11-11 | |

   Cada migração perdeu contratos implícitos (`BREW_PREFIX` deixou de ser exportado, caminhos `lib/` → `scripts/lib/`) e gerou uma leva de regressões.
3. **Acoplamento por estado global de shell.**
   - 362 `source`, 223 arquivos com `set -u` e funções sem namespace: o `fail()` do `log.sh` sobrescreve o do `assert.sh`.
   - 59 arquivos do workstation leem o identity por caminho fixo, sem nada declarado num schema.
4. **Testes que passavam enquanto a máquina real falhava.**
   - 793 asserts são grep estático. No `regression-recent-fixes.test.sh`, 93 de 102 asserts são "o texto existe no arquivo".
   - O "225/225 verde" do status contava esses greps.
5. **Implementações duplicadas.**
   - `deploy_one` definido duas vezes com assinaturas diferentes.
   - Cinco loggers.
   - O mesmo manifest lido por dois parsers, um em bash com `eval` e outro em TS.
6. **Vazão de agente sem remoção.** Rajadas de commits, correções de auditoria em código que depois morreu, e planejamento crescendo mais rápido que o código.

**Por que foi abandonado:** verificar o sistema ficou mais caro que estendê-lo. Toda sessão fechava com "local, sem push" ou "sem teste real".

**Cadeias típicas de quebra:**
- Uma variável global setada dentro de `$(...)` se perde no subshell, e o `set -u` aborta.
- Um refactor do engine passou a rodar itens em subshell sem exportar `BREW_PREFIX`.
- `pipefail` com `cmd | grep -q` dá ~50% de falso negativo.
- `| tee` no runner tira o TTY, e por isso o chsh e o login do atuin nunca rodaram numa máquina real.
- Menu e auto-update escreviam no mesmo `config.env`, e o resultado foi que todo login do zsh quebrava.

## 3. O `machine/` do App-A já repete o padrão

Em 5 dias foram 54k linhas adicionadas. 90 dos 94 commits de correção consertam um arquivo mexido menos de 48h antes, 88 deles com menos de 6h.

| Sinal | Evidência |
|---|---|
| Arquivos-deus | `site/sync.sh` 1.600 linhas (hosts, certificado, ACL, vhost, rollback, Windows); `doctor.sh` 1.496; `m_module_prepare` com 211 linhas |
| Estado global | O `common.sh` carrega 15 bibliotecas (262 funções) em todo script. 93 globais `M_*` são lidas fora da `lib/`, e funções devolvem resultado por global. Hooks são `source`ados e herdam tudo, inclusive o `set -x`, que vazou senha. |
| Duplicação | `os_release_value` definida 5 vezes. Os helpers de senha/SQL foram escritos três vezes (mysql, postgres, redis), e o mesmo vazamento foi corrigido três vezes. `assert_*` redefinidos em 28 das 33 suítes. |
| Fakes no lugar do real | 261 fakes escritos à mão, um conjunto por suíte. A TUI só é testada contra 24 scripts falsos. Testes conferem argv exato. Nenhum critério A1–A14 foi provado numa distro real. Bugs só apareceram no real: o `test` do uutils ignora ACL, `ss -p` sem root, `certutil` sai com 0 sem o certificado, polkit escondido pelo sudo sem senha. |
| Contrato implícito | O `--fix` do doctor rodava `install` num serviço só parado, o que recriaria bancos. O hook não declara efeito colateral. |
| Cartão inventando estrutura | O plano definia só os tipos de módulo. O formato dos segredos, os helpers, os fakes, a agregação do doctor e o vocabulário de estado foram inventados cartão a cartão. "Não mexa em X (outro cartão está escrevendo)" virou cópia de código. Retrabalho: T22 com 10 rodadas de revisão, T18 com 9. |

**Conclusão:** portar o **comportamento** do `machine/` (contrato, critérios de aceite e os casos de borda registrados nos commits de correção), não o **formato**.

## 4. O desenho v2 repete o mesh? Cada causa contra o v2

| Causa do mesh | Como está no v2 (`2026-12-14-devstack-escopo.md`) | Risco |
|---|---|---|
| 1. Escopo sem governo | O v2 soma o que o mesh tinha de bom e o que o `machine/` tinha, e ainda acrescenta: poliglota, serviços, sites, workers, pack Laravel, cofre com 6 tipos, files, SSH, upgrade, clean, remove, TUI, check de prod, config do Claude. É **maior que o mesh** e não tem lista de não-objetivos com dente. | **Alto** |
| 2. Arquitetura depois | O v2 tem um mapa de pastas, mas não tem interfaces, regras de dependência nem ADRs. A primeira leva de cartões inventaria a estrutura, como no `machine/`. | **Alto** |
| 3. Estado global de shell | O núcleo em Go resolve dentro do núcleo. Mas o catálogo continua em "hooks bash", que vira o mesmo problema se forem `source`ados ou se forem a regra. | **Médio** |
| 4. Testes falsos | O e2e real só chega na F7, depois de F0–F5. É o "primeiro e2e no commit 655" de novo. | **Alto** |
| 5. Duplicação | Go tipado ajuda. Faltam a fonte única para schema, docs e help, e um detector de duplicação no gate. | Médio |
| 6. Vazão sem remoção | Pipeline do delegate sem orçamento de retrabalho, sem worktree própria por execução e sem métrica de saúde. | **Alto** |
| TUI como sumidouro | O menu TS foi o maior sumidouro de correções do mesh (23 fix + 15 feat), e a TUI do `machine/` só tem fakes. O v2 põe a TUI na F1. | Médio |
| Docs inchados | O v2 não tem limite para status e planos. | Baixo |

O que o v2 já acerta:
- **Núcleo tipado**, que tira o estado global de shell de dentro do núcleo.
- **mise**, que reduz escopo: o tópico de linguagens do mesh tinha 5k linhas e morreu, e agora cada linguagem custa quase nada nosso.
- **Config declarativa num arquivo só**, validada por schema.
- **Remoção com dono e hash.**

## 5. O que muda

As respostas a cada causa estão em `2026-12-14-devstack-escopo.md`, que é a única fonte:

| Causa | Onde está a resposta no escopo |
|---|---|
| 1. Escopo sem governo | Decisões 16 e 19; Governo do escopo; Marcos |
| 2. Arquitetura remendada depois | Arquitetura, congelada no M0 por ADRs, antes do primeiro cartão |
| 3. Estado global de shell | Arquitetura → Regras: hooks como processo, sem estado global, vocabulários tipados |
| 4. Testes falsos | Qualidade → Testes: contrato fake × real, e2e real desde o M0, sem grep estático |
| 5. Duplicação | Fonte única gerada do código; `dupl` na CI; código compartilhado em cartão próprio |
| 6. Vazão sem remoção | Processo com o delegate: orçamento de retrabalho, worktree por execução, status limitado, sinais de alerta |
| TUI como sumidouro | Decisão 17: CLI primeiro, TUI depois do M4 |
