# 0009. Contrato de plataforma

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: O produto em uma frase, Arquitetura › Contrato de plataforma (ADR 9), Tipos de recurso e providers, D14; decisões do operador: n.º 3, 10, 25)

## Contexto

A primeira plataforma a provar é o WSL, mas o `wsl` não é um sistema à parte: é um Ubuntu com partes do Windows por cima (CA no Root store, hosts, firewall, `.wslconfig`). O preflight de produção precisa observar um servidor Ubuntu sem WSL, e o Mac e o Linux nativo como plataforma de desenvolvimento ficam para depois. No mesh, o código de cada sistema se espalhou pelos módulos, e a revisão do escopo apontou que faltava porta para caminhos absolutos e que units do systemd apareciam no modelo de recursos. Sem um contrato, o adaptador do Mac viraria reescrita.

## Decisão

**Porta.** `Platform` é uma porta de `internal/host` (só interface). Os adaptadores ficam em `internal/platform/{linux,wsl,macos}` e implementam essa porta. O `cmd/devstack` escolhe o adaptador e o injeta; providers e `app` falam só com a porta. **Implementado (M1-23, M1-LIGA e M1-31):** o `cmd` tem o ponto da escolha (`platformAdapter`) e monta o `ReadExec` do adaptador com a declaração dele, separado do de cada provider; o provider que fala com a `Platform` recebe a do adaptador (`TestAdaptador`). Sem adaptador, `check` e `install` saem "não verificado", "plataforma não suportada", antes de qualquer efeito (`TestSemPlataforma`). A escolha é pelas sondas: o `wsl`, quando `linux.Probe` e `wsl.Probe` dizem sim, e o `linux` nos outros Linux (`TestPlatformAdapter`). O resto, com o Mac, é plataforma sem adaptador.
- **Porta mínima, com o primeiro adaptador** (decidido pelo operador em 2026-12-15, D05-104, tamanho da porta `Platform`; o momento mudou no mesmo dia pela escolha 6 do [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md)): a porta e o vocabulário de plataforma nascem com o primeiro adaptador (D12 e D14), por ADR, só com o que ele usa, e crescem por ADR quando um provider pede uma área nova. O D06 não tem nenhum dos dois, porque o hello do D07 não os usa e uma porta sem consumidor é o AP-7. A lista abaixo é o que os adaptadores cobrem ao fim.

**O que um adaptador cobre:**
1. pacotes do sistema;
2. gestor de serviços, do sistema e do usuário;
3. caminhos do sistema: configuração de serviço, vhosts, CA, sockets;
4. CA e hosts;
5. rede e firewall;
6. terminal;
7. PATH da sessão SSH.

**Adaptadores:**

| Adaptador | O que é | Aplica? |
|---|---|---|
| `linux` | base Ubuntu: apt, systemd, caminhos do Ubuntu | sim; o e2e Linux o usa no container. Em servidor, o preflight de prod o usa só para observar (ADR 0003) |
| `wsl` | o `linux` mais as partes Windows: CA no Root do Windows, hosts, firewall, `.wslconfig` | sim; é a plataforma de desenvolvimento provada |
| `macos` | responde "não suportado" | não |

- **Detecção e WSL sem interop** (decidido pelo operador em 2026-12-15, D05-65): o `cmd` detecta o WSL pelo kernel, sem depender do interop. Sem interop, as partes Windows do `wsl` saem "não verificado" (código 2) no `check`, e o `install` para antes de aplicá-las. É o caso da distro dos agentes (decisão 25). **Implementado na leitura (M1-31):** a detecção (`TestProbe`, `TestPlatformAdapter`) e o "não verificado" sem interop (`TestSemInterop`, `TestCheckSemInterop`). **Implementado na escrita (M1-33), sem prova no Windows até o M1-34:** o Linux muda primeiro e o Windows depois ([ADR 0029](0029-plataforma-wsl.md), itens 4 e 5). Sem interop, ou sem o aceite da pessoa, o que já foi feito no Linux fica, e rodar de novo completa (`TestEscritaSemInterop`, `TestSemAceite`). **Container sobre o kernel do WSL é `linux`** (M1-31-fix): ele não tem lado Windows. É container quando não há `/run/WSL` e há um destes sinais: `/run/.containerenv`, `/.dockerenv`, ou `/run/systemd/container` com texto que não é `wsl`. Com a `/run/WSL`, é a distro, ainda que importada de uma imagem com o `/.dockerenv`; sem nenhum sinal, vale o kernel (`TestProbeContainer`).
- Linux nativo como plataforma de desenvolvimento (CA nos navegadores, hosts e firewall locais) e o Mac completo ficam para depois. São não-objetivos até lá (`docs/SPEC.md`).
- **Partes Windows do `wsl`** (entregues no D14, a partir do comportamento do `machine/`, com nomes próprios da devstack): tarefa SYSTEM com SHA e heartbeat, com script e hash numa pasta que só o administrador escreve; hosts limitado a `.test`; CA no Root do Windows; firewall e `.wslconfig`; binfmt do WSLInterop e caminho absoluto do `powershell.exe`.
- **Isolamento:** nenhum código fora de `internal/platform/` testa o nome da plataforma nem escreve um caminho absoluto do sistema. Units do systemd, launchd e caminhos do sistema nunca aparecem no modelo de recursos (ADR 0001).
- **Lints de plataforma e de caminho absoluto** (decidido pelo operador em 2026-12-15, D05-27): os dois ficam proibidos fora de `internal/platform/`. Fora dessa pasta, o lint recusa comparação com `runtime.GOOS` ou com o nome de uma plataforma, e string literal com caminho absoluto do sistema (`/etc`, `/usr`, `/var`, `/run`, `/lib`, `/opt`). Os lints entram num cartão de gate próprio, com fixtures negativas, na mesma leva do D06, junto com os outros lints do D01 ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)). **Implementado** no cartão de lints do D06, no `gatelint` ([ADR 0024](0024-analisador-proprio-do-gate.md)), em `.go` de produção, e em teste onde o subitem diz:
  - L-PLAT (a), também em teste: comparação ou `case` com `runtime.GOOS`, com um literal de nome de plataforma (`linux`, `darwin`, `windows`, `wsl`, `macos`) ou com um valor de `domain.PlatformID`, inclusive convertido em texto (também no `switch` sobre ele), fora de `internal/platform/` e do `gatelint`, que guarda os nomes. O valor do tipo também é aceito em `internal/domain`, que o declara. Passar, guardar ou devolver o valor é livre;
  - L-PLAT (b), também em teste: build constraint com GOOS e sufixo de GOOS no nome do arquivo, fora de `internal/platform/` e de `internal/host/real` (a exceção abaixo);
  - L-ABS: literal de texto que começa por `/etc`, `/usr`, `/var`, `/run`, `/lib` ou `/opt`, seguido de `/` ou do fim, fora de `internal/platform/` e do `gatelint`, que guarda os prefixos.
  - **O que deixam passar:** o nome de plataforma montado em tempo de execução ou passado a uma função em vez de comparado (`strings.EqualFold(runtime.GOOS, "linux")`); o valor de `PlatformID` usado como índice de mapa, passado a `slices.Contains`, dentro de struct ou ponteiro comparado, redeclarado como outro tipo ou copiado para uma `string` comparada com variável; e o caminho montado aos pedaços (`"/e" + "tc"`) ou num teste.
  - **Exceção do lint de plataforma** (decidido pelo operador em 2026-12-15, D05-99, exceções de AP-2 e de plataforma): build constraint (`//go:build linux`) e o sufixo `_linux.go` no nome do arquivo são aceitos fora de `internal/platform/` só em `internal/host/real`, que vai precisar deles para encerrar a árvore de processos (D05-69, ADR 0010). A exceção do AP-2 está no [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md). **Implementado** no L-PLAT (b).
- Um adaptador não importa outro adaptador nem um provider; um provider não importa um adaptador ([ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md)).

**Decisões de 2026-12-22**

- **Como o `wsl` reusa o `linux`** (decidido pelo operador em 2026-12-22, D05-64): o `cmd` constrói o `linux` e o passa ao construtor do `wsl`, que delega a ele o que não é Windows. A regra do `depguard` entre adaptadores fica como está. **Implementado (M1-31):** o adaptador `wsl` tem um `ReadExec` próprio no `cmd` (`windowsExec`). A chamada traz o caminho absoluto do `powershell.exe`, e a pasta dele vira o `PATH` inteiro dela: o da pessoa não conta, e a declaração continua só com o nome do programa. A resposta do Windows, ou o erro, vale para todos os recursos até um Applier rodar um comando (`TestWindowsUmaLeitura`, `TestWindowsErroUmaVez`).
- **`macos`** (decidido pelo operador em 2026-12-22, D05-87): toda operação devolve um erro tipado de `domain`, e a CLI sai 2 com "plataforma não suportada", antes de qualquer efeito. O código é 2 porque nada foi verificado ([ADR 0006](0006-saida-schema-1-e-codigos-de-saida.md)). **Implementado (M1-31):** `macos.New` devolve o erro em toda operação (`TestTudoSemSuporte`). O `cmd` não o monta: ele deixa o Mac sem adaptador, e por isso para antes de qualquer efeito (`TestSemPlataforma`).

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Adaptador isolado de providers e de outros adaptadores | `depguard` (regra `adapters`) e `scripts/depguard_test.sh` | existe |
| Nome de plataforma fora de `platform/` | L-PLAT do `gatelint`, nos passos "gatelint" do gate (um por GOOS); testes com fixture que viola (1), que cumpre (0) e que quebra (2), e desligar cada parte ou exceção derruba o teste | existe (cartão de lints do D06; o valor de `domain.PlatformID` entrou no M1-28, provado por `TestPlatID`) |
| Caminho absoluto fora de `platform/` | L-ABS do `gatelint`, nos passos "gatelint" do gate; testes como os do L-PLAT | existe (cartão de lints do D06) |
| Adaptador igual ao real | `TestContratoAreas` e `TestContratoRecusas` comparam o adaptador `linux`, sobre disco e comandos falsos, com a `Platform` do `testkit`. Com o sistema real, a prova é o e2e (ADR 0012): o `linux` no container, as partes Windows no runner Windows | os testes do `linux` existem; o job `e2e-wsl` ainda não rodou com os casos do Windows (ADR 0029) |
| `macos` não suportado | `TestTudoSemSuporte`, do adaptador, e `TestSemPlataforma`, do `cmd` | existe (M1-31) |
| WSL detectado sem interop; partes Windows saem 2 sem interop (D05-65) | `TestProbe`, `TestProbeContainer` e `TestSemInterop`, do adaptador `wsl`; `TestPlatformAdapter` e `TestCheckSemInterop`, do `cmd` | existe (M1-31), com o Windows de mentira; o caso real é o `sem_interop` do runner (ADR 0029) |

## Consequências

- O adaptador do Mac é um pacote novo atrás da mesma porta, sem mudar providers nem `app`.
- O preflight de prod reaproveita o `linux` sem código próprio, só com o executor de leitura.
- Toda parte Windows tem fake no `testkit` e contrato contra o real no runner Windows (ADRs 0012 e 0025).
- Os lints de plataforma e de caminho absoluto pedem manter a lista de prefixos. O teste fica fora do lint, para não dar falso positivo; um caminho montado em tempo de execução escapa e fica com a revisão.
- A distro dos agentes tem interop e automount do Windows desligados (decisão 25): lá, as partes Windows do `wsl` não alcançam o Windows e saem "não verificado" (D05-65).

## Alternativas descartadas

- **`if runtime.GOOS`/nome da distro espalhado pelo código:** é o que o mesh fazia; cada plataforma nova vira caça a condicionais.
- **Um adaptador `wsl` independente do `linux`:** duplicaria apt, systemd e caminhos (AP-4).
- **Mac agora:** sem consumidor e sem máquina de prova (decisão 16).
- **Porta com as sete áreas já no D06** (D05-104): assinaturas sem consumidor, escritas antes do provider que as usa (AP-8).
- **Detectar o WSL pelo interop** (D05-65): na distro dos agentes, sem interop, o adaptador errado seria escolhido em silêncio.
- **Recusar build constraint também em `host/real`** (D05-99): o encerramento da árvore de processos pede código só do Linux.

## Em aberto

Nenhum item.
