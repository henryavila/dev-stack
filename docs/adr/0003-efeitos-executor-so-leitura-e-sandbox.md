# 0003. Efeitos, executor só leitura e sandbox

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Modelo; Regras de código, "Efeito declarado"; "`check` e prod só leitura (ADR 3)"; Execução do `install`, `remove` e `ensure`; Infraestrutura de e2e, Container Linux; Provas A11 e A18; M0, D04 e D05; decisões do operador: n.º 3 e 8)

## Contexto

O devstack segue o ciclo desejado → observado → plano → aplicar. Duas coisas podem dar errado nesse ciclo:

- **Aplicar sem saber o que a ação faz.** No motor antigo (`machine/` do App-A), o `--fix` rodava o "install" de um módulo para consertar um serviço que estava só parado, e esse install recriaria os bancos e os usuários do MySQL (AP-6).
- **Um "só leitura" que só vale no papel.** Na revisão do escopo, o `ReadOnlyExecutor` filtrava apenas o `Apply`. `Observe`, a porta `Exec`, os hooks e o `doctor` do projeto continuavam livres para mudar o host. O `check` roda em máquina de desenvolvimento e o preflight roda em servidor de produção (decisão 8): nos dois, mudar o host é inaceitável.

## Decisão

**Efeito declarado**

1. Toda `Action` de `internal/domain` tem um `Effect`. O vocabulário é um tipo enumerado definido uma vez em `domain`, nunca string solta (AP-5):

   | `Effect` | O que a ação faz | Exemplo |
   |---|---|---|
   | `read` | só observa; o host fica igual | conferir se o binário roda |
   | `create` | cria um recurso que não existia | instalar pacote, criar banco |
   | `start` | sobe um serviço que existe e está parado | serviço parado vira `start`, não reinstalação |
   | `rewrite` | muda um recurso que já existe | `ALTER USER` quando a senha do banco diverge |
   | `destructive` | remove recurso ou dado | remoção do que o devstack criou |

   **Valor zero inválido** (decidido pelo operador em 2026-12-15, D05-38): o valor zero de `Effect` não é nenhum dos cinco, e o executor recusa a `Action` que o tem. Uma `Action` montada como literal sem `Effect` não passa. **Implementado no D06:** `domain.Effect` tem base `string` e os cinco valores; `Effect.Valid` é falso para `""`, e `Action.Validate` recusa a ação com o efeito zero com `ErrInvalidEffect` ([ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md)). Quem chama `Validate` antes de todo `Apply` são o harness do `testkit` (D06-KIT) e o executor, que é o `install` de `internal/app` (M1-11).

2. `Apply` só é chamado pelo executor. O executor recebe o conjunto de efeitos que o comando permite e recusa a ação com efeito fora dele. O escopo fixa o conjunto só para o `doctor --fix` (item 3) e para o `check` (itens 5 e 6); os outros comandos estão na tabela "Efeitos permitidos por comando", abaixo.
3. `doctor --fix` só aplica `start`. Nunca aplica `create`, `rewrite` nem `destructive`. Ampliar esse conjunto exige ADR novo.
4. Ação `destructive` nunca roda sozinha numa retomada de `install` (ADR 0010).

**Executor só leitura**

5. `check` e o preflight de prod usam o `ReadOnlyExecutor`. Ele não aplica **por tipo**: não tem método que aplique, e o erro aparece na compilação, não em tempo de execução. **Implementado no `check` (M1-11):** `app.Check` recebe `app.ReadDeps`, que só guarda `Observer`, e o `cmd` não monta `Applier` para ele; `TestCheck` roda com um disco que acusa qualquer escrita e sem o estado. O preflight de prod chega no M4.
6. No `check` e em prod, os providers recebem só portas de leitura: o FS sem método de escrita e um `Exec` restrito aos comandos de observação que cada provider declara.
   - **Formato da declaração** (decidido pelo operador em 2026-12-15, D05-36): cada provider declara uma lista de programas e de prefixos de argumentos, entregue no construtor do `Exec` só leitura. É um formato só, para todos os providers (AP-4). **Implementado no D06:** `domain.Observation` e `domain.Match` (D06-DOM) e a porta `host.ReadExec`, que recusa o comando fora da declaração com `host.ErrUndeclared`; o comportamento é provado pelo fake do `testkit` (D06-KIT) e pelo `host/real`. O `cmd` monta o `ReadExec` de cada provider com a declaração do próprio descritor (M1-11, `TestObservers`).
   - **`Observe` só com portas de leitura em todos os comandos** (decidido pelo operador em 2026-12-15, D05-37): a interface de provider entrega ao `Observe` só portas de leitura também no `install`, no `ensure` e nos outros comandos que aplicam, não só no `check` e em prod. **Implementado no D06:** `provider.Observer` só tem `Observe`, e o construtor `NewObserver(host.ReadPorts)` de cada provider não recebe porta de escrita (ADR 0023); conferido por `TestReadFSSemEscrita`, `TestReadExecSemRun` e `TestObserverSemApply`.

**Código do projeto** (`step.check` e o `doctor` do projeto)

7. **Em prod, nunca roda.** O preflight só observa pelos providers.
8. **No `check` de desenvolvimento, roda sem sudo dentro do `bwrap`**, com estas propriedades:
   - o sistema inteiro é montado só leitura;
   - o `/run` vira um `tmpfs` vazio, sem os sockets do D-Bus e do systemd, para o código não pedir ao systemd que execute algo fora da sandbox;
   - os sockets dos bancos que o projeto declara (`/run/mysqld`, `/run/postgresql`) voltam montados só leitura, para o `doctor` falar com o banco;
   - o socket do FPM nunca entra: por ele, uma requisição FastCGI executaria PHP no processo do host, fora da sandbox;
   - `/tmp` e as pastas de rascunho que o projeto declara (`doctor.scratch`, por exemplo `storage/` do Laravel) ganham `tmpfs` descartável;
   - a rede do host fica.
9. O `doctor` do projeto só roda no `check` se o projeto declarar `doctor.read_only = true`.
10. **Sem `bwrap` usável**, o código do projeto não roda e o item sai "não verificado", com o código 2 ([0006](0006-saida-schema-1-e-codigos-de-saida.md)). A CI trata o código 2 como falha.

**Lint do vocabulário de `Effect`** (decidido pelo operador em 2026-12-15, D05-27): o lint de AP-5, que recusa literal solto no lugar do tipo, entra num cartão de gate próprio, com fixtures negativas, na mesma leva do D06, junto com os outros lints do D01 ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)). **Implementado** no cartão de lints do D06: o L-AP5 do `gatelint` ([ADR 0024](0024-analisador-proprio-do-gate.md)) recusa, fora de `internal/domain` e dos testes dele, a expressão constante cujo tipo é de vocabulário e que não é a constante declarada em `domain`, como `domain.Effect("read")` ou o `"read"` passado onde se espera um `Effect`. **O que deixa passar:** o texto guardado numa `string` sem tipo (`if s == "read"`) e a conversão de uma variável `string` (`domain.Effect(s)`).

**O que o devstack garante:** o `check` não muda arquivos, serviços nem pacotes do host. Os dados do banco ficam sob o contrato do projeto, que declara `doctor.read_only`.

**Decisões de 2026-12-22**

- **Opções do `bwrap`** (decidido pelo operador em 2026-12-22, D05-80), medidas no D04 no runner da CI, no Podman e no WSL ([relatório do D04](../../.ai/research/2026-12-15-d04-container-bwrap/README.md)):

  ```
  bwrap --ro-bind / / --dev /dev --tmpfs /run --ro-bind /run/<banco> /run/<banco> \
    --tmpfs /tmp --tmpfs <scratch> --die-with-parent --unshare-pid <comando>
  ```

  `--die-with-parent` e `--unshare-pid` andam juntos: sem os dois, um processo em segundo plano sobrevive ao `check`; só com o segundo, quem lê a saída trava. Cada propriedade do item 8 tem um teste negativo no e2e. **Ainda não implementado (M3: é lá que chegam o `step.check` e o `doctor`, os primeiros que o usam).**
  - **Limite aceito:** a rede do host fica, então os sockets Unix abstratos do host continuam alcançáveis de dentro.
  - **Windows:** no WSL, o `.exe` não roda de dentro, porque o socket do interop fica no `/run`, que a sandbox esconde. O e2e no WSL confere.
  - **Terminal:** não se usa `--new-session`. O kernel dos três ambientes já nega o TIOCSTI (`dev.tty.legacy_tiocsti=0`).
- **`bwrap` usável** (decidido pelo operador em 2026-12-22, D05-81): antes do código do projeto, o devstack roda `bwrap <as mesmas opções> true`. Se falhar, vale o item 10. Só achar o binário não basta: no D04 o `bwrap` instalado falhou com `setting up uid map: Permission denied`. O custo medido é de 3 a 10 ms por `check`. **Ainda não implementado (M3: é lá que chegam o `step.check` e o `doctor`, os primeiros que o usam).**
- **Efeitos permitidos por comando** (decidido pelo operador em 2026-12-22, D05-44). **Implementado (M1-11)** para `check` e `install`, em `internal/app`: o `install` confere a ação antes do `Begin`, e a recusada sai `fail` sem entrar no journal (`TestEfeitosPorComando`, `TestInstallRecusaEfeitoForaDoConjunto`). Os outros comandos entram na função com o cartão de cada um. No M1 o `install` não aplica `destructive` de jeito nenhum:

  | Comando | Efeitos permitidos | Observação |
  |---|---|---|
  | `check` (inclusive `--profile=prod`) | `read` | `ReadOnlyExecutor` |
  | `doctor --fix` | `read`, `start` | item 3 |
  | `install` | `read`, `create`, `start`, `rewrite` | `destructive` só com o plano mostrado e confirmação; nunca na retomada (ADR 0010) |
  | `ensure` | `read`, `create`, `start` | sobe o serviço pedido; não reescreve nem remove |
  | `step run` | `read` e os efeitos que o step declara | sem declaração no TOML (ADR 0007), recusa |
  | `remove` | `read`, `destructive` | só com `--apply`; dados e recursos "adotados" só com flag e confirmação por item |

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Toda ação `read` deixa o fake igual; toda ação que muda o fake declara outro efeito | teste de contrato no harness do `testkit` | existe desde o D06 (`testkit.Contract`, passo 5); roda em cada provider do D13 em diante |
| Vocabulário de `Effect` sem literal solto | L-AP5 do `gatelint`, nos passos "gatelint" do gate; testes com fixture que viola (1), que cumpre (0) e que quebra (2), e desligar a regra derruba o teste | existe (cartão de lints do D06) |
| Valor zero de `Effect` recusado | testes de tabela de `domain` (`TestEffects` e `TestActionValidate`) | existe desde o D06 (D05-38) |
| `Observe` só com portas de leitura, em todo comando | o tipo da interface de provider | existe desde o D06 (`internal/host/host_test.go`, `internal/provider/provider_test.go`) |
| Estado do host igual antes e depois do `check` | A11: parte 1 (providers do M1), parte 2 (`step.check` e `doctor` no `bwrap`, sem `bwrap` sai 2) e parte 3 (`check --profile=prod` não roda código do projeto) | M1, M3 e M4 |
| `destructive` não roda sozinho na retomada | A18 | M1 |
| `bwrap` funciona no container do e2e | hello do D07 (sem `bwrap`, o hello falha) | D07 |
| Efeitos permitidos do `check` e do `install` | `TestEfeitosPorComando`, em `internal/app` | existe desde o M1-11 |
| Efeitos permitidos do `doctor --fix` | revisão de outra família; a linha dele no teste acima | M3 |

## Consequências

- O plano mostra o efeito de cada ação antes de aplicar, e o filtro por efeito sai de um lugar só, o executor.
- O `check` pode rodar em qualquer hora e em prod sem medo, e não precisa da trava global (ADR 0010).
- Cada provider paga o custo de declarar os comandos de observação e de classificar cada ação.
- O `check` de um projeto depende do `bwrap` no host. Onde o AppArmor ou o namespace de usuário o bloqueiam, o item sai 2 e a CI falha: é melhor falhar fechado do que rodar código do projeto sem sandbox.
- O `doctor --fix` fica estreito de propósito. Qualquer conserto que peça outro efeito além de `start` exige ADR que amplie o conjunto. Um exemplo previsto é a quarentena do hot file do Vite, guardada em "Depois"; o escopo não diz o efeito dela.

## Alternativas descartadas

- **Filtrar só o `Apply` em tempo de execução.** Foi o desenho que a revisão recusou: `Observe`, `Exec` e hooks continuavam podendo escrever.
- **Rodar o código do projeto no `check` sem sandbox, confiando no projeto.** O `step.check` e o `doctor` são código arbitrário; sem sandbox, o "só leitura" vira promessa.
- **Container (Docker, Podman) como sandbox.** Containers são não-objetivo do produto (decisão 3).
- **Rodar o código do projeto também em prod.** O preflight observa o servidor de produção; código do projeto ali é risco sem ganho.
- **Sem `bwrap`, rodar mesmo assim e avisar.** Um aviso não impede a escrita; o item sai 2.
- **Construtor obrigatório de `Action`** (D05-38): uma `Action` montada como literal escaparia.
- **Cada provider declarar os comandos de observação no formato que quiser** (D05-36): cada um inventaria um formato (AP-4).
- **Portas só de leitura apenas no `check` e em prod** (D05-37): um `Observe` que escreve passaria no `install` e só quebraria no `check`.

## Em aberto

Nenhum item.
