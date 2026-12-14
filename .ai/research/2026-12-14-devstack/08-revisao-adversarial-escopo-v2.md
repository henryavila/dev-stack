# Revisão adversarial do escopo v2

Data: 2026-12-14. Objeto: `.ai/plans/2026-12-14-devstack-escopo.md`, lido junto com o v1, o post-mortem, as pesquisas 01–07, `antipatterns.md` e a camada de IA.

## Como foi feita

- **Ângulos:** três, cada um revisado por dois modelos de famílias diferentes. O plano foi escrito por Claude, e nenhum dos revisores é Claude.
- **Revisores:** Codex (`codex-review`, gpt-6.1-sol) e Savant (`savant-review`, SubQ Savant 1.4).
- **Execução:** pelo runner do `atomic-skills:delegate`, só leitura, com comandos (`nl`, `grep`, `sed`) rodados como prova.

| Ângulo | Codex | Savant |
|---|---|---|
| R1. Coerência e completude | 13 achados (7 major) | 18 (10 major) |
| R2. Arquitetura e risco técnico | 16 (4 major) | 16 (3 major) |
| R3. Qualidade e processo contra o post-mortem | 24 (7 major) | 18 (9 major) |

A severidade do runner foi feita para diffs de código. Aqui, a ordem abaixo é do orquestrador: primeiro o que trava o M0, depois os riscos de desenho e por último o que ainda depende de disciplina. Os achados marcados **✔** foram conferidos no texto do plano pelo orquestrador. A sigla C1/S2 etc. diz quem achou: C1 é o Codex no ângulo R1, S2 é o Savant no R2, e assim por diante.

Dos 40 majors, 38 se confirmaram. Os dois descartados são do Savant:
- S1-F03: usar o `gh` não contradiz adiar a integração com o GitHub.
- S2-F03: a diferença entre 21k e 34k vem de contar ou não os testes.

As saídas brutas (`dsplan-r{1,2,3}-{codex,savant}`) ficam no estado do runner, fora do git.

## A. Bloqueia o M0: corrigir o plano antes de começar

1. **✔ As provas dos marcos vêm antes do que elas provam.** (C1, C3, S1, S2: convergência de 5 das 6 revisões)
   - O M1 (`escopo:376`) cobra a A2, que exige workers (`v1:144`). Os workers só chegam no M3 (`escopo:390`).
   - O M1 também cobra o passo 4 da A1, que é o cofre e só chega no M2.
   - O M4 (`escopo:400`) cobra a A1 completa e a A8. Elas dependem do perfil pessoal (`v1:84`) e do provider `file`, que só chegam no M5 (`escopo:404`).

   Correção: repartir as provas por capacidade e mudar a ordem ou o conteúdo dos marcos.

2. **✔ O D12 faz no M1 a limpeza dos nomes antigos** (`AppWindowsSync`, `app-root-ca`, `app-sshd`, `/etc/app-a`, em `escopo:374`). Só que o `machine/` "continua servindo o App-A sem mudança até o M4" (`escopo:332`), e o relatório 03:75 diz que essa renomeação deixa órfãos a tarefa, a CA e o hosts. (C1, C2, S1, S2)

   Correção: mover a limpeza para uma migração explícita no corte do M4, com adoção e recuperação.

3. **✔ O fluxo herdado da v1 não foi ajustado à v2.** O `escopo:5` diz que só o passo 5 muda. (C1, S1, S3)
   - O passo 2 ainda instala o Go e a TUI (`v1:83`), contra o binário estático e a decisão 17.
   - O passo 4 e a lista de interações pedem a "senha do cofre do time" (`v1:85`, `v1:89`), mas o cofre agora é por recipients.
   - O fluxo só clona a `app-a`, mas promete três sites (`v1:85`, `v1:87`). Pela linha 395, cada repositório declara só os próprios sites.
   - As linhas 5 e 39 se contradizem: uma diz que a seção Decisões da v1 foi substituída, a outra que "todas as da v1 continuam".

   Correção: reescrever o fluxo e as interações humanas dentro da v2 e parar de herdá-los.

4. **✔ "A1–A7 da v1 continuam… Todas são automatizadas" (`escopo:443`) é falso por dois motivos.** (C1, C3, S1, S2, S3)
   - A A1 tem pontos ✋ do operador e a A7 é feita num Windows formatado.
   - A A3 trocou o PHP 8.5/8.6 pelo 8.3/8.5 (`escopo:391` contra `v1:145`) sem dizer que trocou.

   Correção: separar os testes automatizados dos aceites assistidos e dizer qual evidência fecha cada marco.

5. **Linux: o adaptador foi adiado, mas o preflight de prod roda em servidor Linux.** (C1, C2, S1)
   - A decisão 10 diz "só WSL" e `escopo:435` põe Linux e Mac em "Depois".
   - Mesmo assim, o preflight `check --profile=prod` é exigido no M4 num servidor sem WSL (`escopo:396`).

   Correção: antecipar um adaptador Linux só de observação antes do M4, com e2e próprio.

6. **O runner self-hosted fica no Windows pessoal do operador, para um repositório público** (decisão 18, `escopo:66`, `escopo:194`). (C2, C3, S2, S3)
   - **Isolamento:** nada restringe PRs de fork. A distro descartável não isola o host: o WSL alcança `/mnt/c`, executa binários do Windows, e o `wsl --shutdown` derruba todas as distros, inclusive a de trabalho. As escritas em CA, hosts, firewall e `.wslconfig` caem no Windows real.
   - **Disponibilidade:** com o runner fora, a regra "o cartão só fecha com o e2e verde" (`escopo:236`) e a release ficam bloqueadas sem prazo. O GitHub derruba um job que fica mais de 24 h na fila.
   - **Continuidade:** o plano não diz o que acontece com o runner depois do M6/A7, quando esta máquina é substituída.

   Correção: rodar o runner só em push de mantenedor, numa VM ou conta dedicada e sem credenciais. Definir o estado "e2e pendente", um fallback e a continuidade.

7. **A arquitetura diz que está "congelada no M0" (`escopo:98`), mas não fecha.** (C2, C3, S1, S2, S3)
   - O D02 só tem 9 ADRs. Não há ADR do cofre, do registry e da identidade de projeto, do modelo de worker e site, do `files`, da CLI nem da estratégia de testes.
   - As 15 "decisões por padrão" continuam sem dono.
   - "Um provider por tipo de recurso" não fecha: `worker` não tem provider, e `phpfpm` não corresponde a nenhum tipo.
   - A tabela de dependências não tem linha para `host`, `provider` raiz, `packs/` e `catalog/`.
   - O contrato de plataforma não tem porta para caminhos absolutos, e as units do systemd aparecem no modelo de recursos.
   - O teto de 15k linhas não diz o que conta como núcleo.

   Correção: escrever esses ADRs ou tirar a palavra "congelada".

8. **D01, D04 e D06 não estão especificados o bastante para virar cartão** (risco do AP-8). (C3, S1, S3)
   - O e2e "hello" não define imagem, privilégios e cgroups do systemd, usuário sem sudo irrestrito, polkit, nem a conta e a limpeza do runner.
   - Os hooks `ai-context-lint` e `adversarial-review` não têm contrato de entrada, saída e código de saída.
   - A lista de termos proibidos "fora do repositório" não tem caminho, dono, nem forma de chegar à CI e ao pre-push. Também não diz como evitar que o próprio job vaze os termos.
   - Falta o comando canônico do gate, que o `CLAUDE.md` promete para o M0.

9. **✔ Repositório público.** (C3, S3)
   - O `v1:84` traz o identificador completo de um repositório pessoal que o próprio v1 declara privado (`v1:16`).
   - O relatório 02 (linhas 60 e 96) tem caminhos absolutos de máquina pessoal, o que o `AGENTS.md` proíbe.
   - A tabela de nomes neutros não tem linha para repositórios pessoais. Falta também confirmar se o repositório pessoal citado em `escopo:422` é público.

10. **✔ O D05 e o D40–D44 mudam a app-a** (CI, `.devstack/`, `deploy.sh`, remoção do `machine/`). Isso bate de frente com a memória `devstack-work-in-dev-stack-repo.md:8`, que diz que uma sessão da devstack nunca commita na app-a. (C3, S3)

    Correção: dizer quem executa esses cartões e em qual contexto.

11. **✔ O `CLAUDE.md:37` prevê uma regra para `internal/vault/**`**, mas a arquitetura põe o cofre em `internal/provider/vault/` (`escopo:112`). A regra nasceria com um `paths:` que nunca casa. (S3)

## B. Riscos de desenho: decidir no ADR do M0 ou do marco

- **O `install` não tem semântica de execução.** (C2, S2)
  - Não há lock global: o único lock é o do `ensure`.
  - Não se sabe o que fica quando a ação N de M falha, nem quando o estado é gravado. Não há retomada nem compensação.
- **"Só leitura por tipo" não chega a `Observe`, `Exec`, hooks e `doctor` do projeto.** (C2, C3, S2, S3)
  - O `ReadOnlyExecutor` só filtra `Apply`.
  - Nenhum teste compara o estado do host antes e depois de um `check` ou de um prod.
- **Cofre.** (C2, S2, S3)
  - A saída de um membro não revoga nada: o histórico do git guarda o ciphertext antigo, e a A10 só prova o arquivo recriptografado. A pesquisa 05:142 recomenda rotacionar.
  - Não há procedimento para perda ou comprometimento da identidade.
  - O `apply` não define permissões, symlinks, drift local nem a precedência sobre as chaves de `.env` geradas.
- **mise e PHP.** (C1, C2, S2)
  - Nenhum passo instala o mise.
  - Não está definido como a versão lida em `composer.json` seleciona o PHP por pasta: o plano não escreve `mise.toml`.
  - Não há lock das versões resolvidas (`node@lts`).
  - Faltam o layout do Sury com `mise link` e a política de atualização do apt.
  - As extensões que os serviços exigem (`pdo_mysql`, `redis`, `mongodb`) ficam fora da união.
- **Serviços que só podem ter uma instância por máquina** (C2, S2): o piso declarado não expressa incompatibilidade entre versões maiores, e não está dito como os pisos se combinam.
- **Perfis.** (C1, C2, S1)
  - O perfil `prod` como sobreposição não diz o que sobrevive do perfil base (sites, workers, cofre).
  - A palavra "perfil" nomeia duas coisas: o perfil pessoal e o perfil do projeto.
- **Preflight.** (C2, S2)
  - O "SHA" do lock é ambíguo.
  - Não há teste de cache adulterado nem de publicação atômica.
- **TablePlus** (S1): copiar o `library.json` com `file` inteiro sobrescreve os campos locais da máquina (relatório 02:51).

## C. Respostas ao post-mortem que ainda dependem de disciplina

- **Regra do consumidor** (C3, S1, S3): não tem gate, e as fixtures justificam qualquer funcionalidade. O M3 entrega serviços e workers antes de o primeiro consumidor real ser registrado no M4.
- **Promessas sem item no D01** (C3, S3): "A CI confere" dependência e pacote novos (`escopo:225`), e "SPEC com não-objetivos verificado na CI" (`escopo:457`). Nenhum item do D01 implementa isso, nem gate para interface nova.
- **Antipadrões sem verificador** (C3, S3): AP-2, AP-5, AP-11 e AP-14, além dos asserts de grep estático (`escopo:198`).
- **AP-9 contornável** (C3): basta desligar o hook ou o job, ou ampliar as exclusões. Os arquivos de governança não estão protegidos.
- **Sinais e regras que ninguém obriga a cumprir:**
  - Os sinais semanais só publicam no resumo do job; ninguém é obrigado a agir. (C3, S3)
  - O orçamento de retrabalho conta por cartão, e cartões de continuação o zeram, como aconteceu com o `-FIN` e o `-DOC` (relatório 07:85). (C3)
  - O limite de 30 linhas do status não está no lint. (C3)
- **"E2e da área verde" não diz como se prova** (C3): falta vincular o resultado ao SHA e recusar execução antiga, pulada ou vazia.
- **Cobertura das provas de plataforma:**
  - O filtro do e2e WSL cobre só `platform/wsl`, `site` e `ca`. (C3)
  - Os contratos do Windows (certutil, tarefa SYSTEM, CA) nunca são comparados com o real. (C3, S3)
- **Riscos do histórico sem teste:**
  - A porta `Exec` não tem timeout nem limpeza de processos filhos; o stub de 2h46 do relatório 07:78 mostra o risco. (C3)
  - A tarefa SYSTEM não tem teste negativo de elevação de privilégio (relatório 07:45). (C3)
- **Remoção** (S1): a regra 6 exige remoção testada desde o primeiro provider, mas o `remove` só nasce no M4.

## D. Provas e entregas que faltam

- **M3** (C1, S1): só tem a A3. Nada prova bancos, `ensure` concorrente, start e ociosidade, workers e isolamento entre worktrees.
- **M6** (C1, S1): a A7 numa máquina nova não prova a limpeza desta máquina, o arquivamento, nem que o Mac continua funcionando.
- **Sem cartão** (C1): `step run`, `doctor` e `windows/install-wsl.ps1`.

## O que os revisores acharam sólido

- O desenho desejado → observado → plano → aplicar, com `Effect` tipado.
- Os pacotes `domain` e `plan` puros.
- O contrato de provider testado contra o fake e contra o real.
- O e2e desde o M0.
- Os limites 400/60 e o `dupl`.
- As regras de remoção por origem e hash.
- O cofre age por membro.
- A TUI adiada.
- Os números do post-mortem, que batem com os relatórios 06 e 07.
- A camada de IA, que aponta só para arquivos que existem.

## Resolução (2026-12-14)

- **Decisões do operador:**
  - e2e do WSL numa VM Windows dedicada, que só roda código confiável;
  - histórico do git não reescrito;
  - rotação de credenciais na saída de um membro;
  - cartões que mudam repositórios da org rodam numa sessão aberta naquele repositório.
- **Primeira rodada:** o escopo v2 foi reescrito no lugar. O Codex conferiu: 70 achados resolvidos, 35 parciais e 26 pontos abertos, inclusive duas regressões (o PowerShell fora do limite de tamanho e a decisão do `.env` do App-A perdida).
- **Segunda rodada:** os 26 pontos foram aplicados no escopo. Mudou, principalmente:
  - o `linux` virou a base do `wsl`;
  - o perfil de projeto ganhou `inherit = false` para o `prod`;
  - entraram uma sandbox para o código do projeto no `check` e o rollback da migração no host;
  - entraram as provas A16–A19;
  - o ruleset do GitHub protege a governança;
  - o verificador de consumidor passou a usar o `docs/consumers.md`.
- **Terceira rodada (revisão do Opus, em contexto limpo):** 22 achados. Aplicados com cinco decisões do operador:
  - a revisão obrigatória sai do ruleset, e a governança passa a depender de checks obrigatórios, do verificador da `main` e de commit assinado pelo operador;
  - o M0 fica enxuto: o verificador de consumidor vai para o D15, os sinais e o trailer para o D16, e os ADRs de cofre, site e worker e `files` são escritos na abertura do marco que os usa;
  - o PR volta a esperar o e2e WSL;
  - `<repo-pessoal>` passa a valer no texto novo;
  - o `expose` vai para "Depois".

  Os demais achados viraram correções diretas:
  - nginx com start `boot` no M1;
  - fixture do M1 ligado a necessidades reais;
  - A1 e A17 do M4 assistidas na máquina do operador;
  - `bwrap` no `check`, e nenhum código do projeto no prod;
  - regra de faixa de versão do PHP;
  - ativação do mise no D11;
  - `ALTER USER` na rotação;
  - adoção genérica por manifesto privado;
  - `sqlsrv` no D30;
  - recusa da porta 443 ocupada;
  - `install-wsl.ps1` no M0 (D07);
  - orquestrador da VM no D15;
  - binário do próprio job no e2e de PR.
- **Quarta rodada (Savant e Hy4 flash):** 20 achados. Aplicados com quatro decisões do operador:
  - merge assinado com chave de hardware FIDO2, conferido por `git verify-commit`;
  - o `doctor` só roda no `check` com `doctor.read_only = true`, e o banco fica sob o contrato do projeto;
  - a fatia M4 da A1 e a A17 rodam na VM do e2e, com o operador presente;
  - sem comando `adopt`: adoção genérica pelo `install` e migração em script privado na app-a.

  Os demais achados viraram correções diretas: a tabela de testes refeita, o `version` no D03, o polkit de fixture no hello, o D05 virou o D17 no M1 com aceite próprio, a A3 sem afirmar a versão da app-b, a identidade de recuperação offline, a A19 no rollback do git-crypt, o `php.binary_env`, o código 2 para "não verificado", o `pull_request_target` pelo SHA do head e sem credenciais, o gatilho e o token do orquestrador, e o limite declarado do verificador de consumidor. A checagem de hot file órfão do Vite, pedida por outra sessão, entrou no pack `laravel` (D32, A13).
- **Quinta rodada (Codex):** 18 dos 20 pontos da rodada 4 resolvidos; 10 achados novos, aplicados:
  - o merge assinado deixa de ser circular: o operador empurra um commit vazio assinado no head do PR, e o ruleset só aceita merge commit;
  - recurso adotado ganha a origem "adotado" e não sai sem flag;
  - o `bwrap` não expõe o D-Bus nem o systemd;
  - o orquestrador roda um job por vez, reservado pelo id;
  - o ADR de site vai para o M1;
  - a A14 deixa de usar `file`;
  - o hot file entra no contrato de escrita, com quarentena;
  - o D64 ganha aceite;
  - o fallback do e2e roda a mesma VM em outra máquina;
  - a memória troca D05 por D17.
- **Sexta rodada (Opus, em contexto limpo):** 35 achados, 3 bloqueando o M0. O plano tinha ido de 473 para 744 linhas em cinco rodadas de remendo. Com cinco decisões do operador, o escopo v2 foi **reescrito numa passada só**:
  - **agentes isolados (decisão 25):** todo agente roda isolado, sem acesso ao token `gh` do operador, ao token do orquestrador nem à chave de assinatura; o D03 tem um teste negativo disso (na sétima rodada, o usuário Linux separado virou uma distro WSL própria);
  - **nome privado neutralizado na árvore:** 18 ocorrências em 6 arquivos e o nome do relatório 02 (agora `02-repo-pessoal-inventario.md`); o histórico fica (decisão 22);
  - **três cortes:** PR de fork não entra (decisão 26, sem `pull_request_target` para fork); o cartão fecha pelo check run do GitHub no SHA, e o atestado assinado fica só no fallback; o antigo D01 virou D01–D03, e a regra de ADR passou a ser por caminho;
  - **hot file do Vite em "Depois":** a app-f não é consumidor registrado (AP-7); o desenho previsto (hook `step` do pack, quarentena pela API do `state`, ADR que amplia o `doctor --fix`) ficou guardado lá;
  - **consolidação:** uma seção única para a VM e o container, a A1 em fatias de uma linha, os itens de cada marco em ordem de execução, e a tabela "o que mudou da v1" tirada do plano.

  Os demais achados viraram correções diretas: reserva do job por rótulo único no `runs-on`; verificador e termos pelo `pull_request_target` da `main` com check de nome único; assinatura FIDO2 a partir do WSL pelo `ssh-keygen.exe`, chave de reserva e bootstrap do `allowed_signers`; experimento do `bwrap` e do container antes do ADR 3; sockets dos serviços e `/tmp` dentro do `bwrap`; origem "criado" para entrada de journal sem "depois" (A18); verbo `vault rotated`; `preflight/fetch.sh` público testado pela A9, com o `deploy.sh` testado na CI da app-a; job pós-release do `bootstrap.sh`; aceite do D15; sessão assistida com a trava do orquestrador; bloco gerenciado e `.gitignore` no `mise.local.toml`; checagem de remoção no harness do `testkit`; dependência externa do runner do delegate declarada como pendência.
- **Sétima rodada (Codex, sobre o plano consolidado):** 26 dos 35 pontos do Opus resolvidos, 9 parciais, nenhum aberto, sem perda de escopo nem vazamento. Os 8 achados novos foram aplicados:
  - os agentes saem de um usuário Linux separado para uma **distro WSL própria** (`devstack-agent`), com interop e automount do Windows desligados, porque pelo `wsl.exe -u root` qualquer usuário da distro alcança a autoridade do Windows;
  - a assinatura FIDO2 a partir do WSL passa por um script do D03, que traduz os caminhos para o `ssh-keygen.exe`, com a versão do OpenSSH do Windows fixada;
  - um único job por execução usa a VM, e o verificador recusa dois jobs ou matriz no rótulo;
  - o socket do FPM não entra no `bwrap` (por FastCGI, ele executaria PHP fora da sandbox);
  - só um `create` interrompido vale como origem "criado"; outra ação interrompida mantém a origem;
  - o fallback roda a VM e o orquestrador em outra máquina e o check vem do próprio Actions, sem atestado;
  - a A9 (parte pública do `preflight/fetch.sh`) vai para o M1, junto da entrega;
  - M0 e M1 em ordem de execução: o experimento do `bwrap` vira o D04, antes dos ADRs; a camada de IA vira o D08, depois do ADR 13; o verificador de consumidor e o orquestrador viram o D11, antes do núcleo.

**Renumeração do M0 e do M1** (as rodadas 1–5 citam os números antigos): D01 → D01, D02 e D03; D02 → D05; D03 → D06; D04 e D07 → D07, com o experimento separado no D04; D06 → D08; D17 → D10; D15 → D11; D10 → D12; D11 → D13; D12 → D14; D13 → D15. O D16 e os demais números não mudaram.
