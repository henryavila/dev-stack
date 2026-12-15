# 0022. Decisões por padrão do produto

- **Status:** Aceito (2026-12-14, confirmado pelo operador). A confirmação vale para a coluna Decisão. A coluna Motivo e a seção "Como é verificado" foram escritas no D05 e entram como registro, não como decisão confirmada.
- **Substitui:** nenhum
- **Origem:** escopo v2 (seção: Decisões por padrão (confirmadas em 2026-12-14)); motivos dos relatórios de investigação 02, 04 e 05 e da revisão adversarial do escopo

## Contexto

As seis rodadas de revisão do escopo deixaram uma lista de escolhas de produto que nenhuma decisão numerada do operador cobria. Sem dono, cada uma seria refeita por um cartão de funcionalidade (AP-8). O operador confirmou a lista inteira em 2026-12-14. Este ADR a registra, uma linha por decisão, para que o código a siga e que mudar uma linha exija ADR novo.

## Decisão

| # | Decisão | Motivo |
|---|---|---|
| 1 | **Repositório e comando:** `henryavila/dev-stack`, licença MIT, comando `devstack`, pasta local `~/code/dev-stack`. | — |
| 2 | **Node global** (mdprobe, atomic-skills): `mise use -g node@lts`, com a versão resolvida travada no `profile.lock` do perfil pessoal, no formato da seção de runtimes do `devstack.lock` ([0007](0007-toml-schema-precedencia-e-locks.md)). | `node@lts` não pode variar entre máquinas. |
| 3 | **União da política de start:** `boot` > `demand` > `manual`. | A app-a quer o mysql sob demanda e a app-c o quer sempre de pé; com os dois registrados, vale a mais forte. |
| 4 | **Extensões de PHP por versão:** a união, por versão, dos `ext-*` do `composer.json`, da lista `php.extensions` dos projetos daquela versão e das extensões que cada serviço declarado exige (`pdo_mysql` para mysql, `mongodb` para mongod, `redis` para redis). | O `composer.json` da app-a é incompleto: o `config.platform` esconde `pcntl` e `posix`, e os serviços trazem extensões próprias. |
| 5 | **Identidade do projeto:** pasta registrada + `project.id`. Worktrees são checkouts do mesmo projeto, e cada uma vira uma instância de worker com isolamento declarado ([0008](0008-estado-do-host.md)). | A app-a e a app-b dividem o mesmo remoto. |
| 6 | **Estado nunca dentro do projeto.** Tudo em `~/.local/state/devstack`, com um dono por arquivo ([0008](0008-estado-do-host.md)). | O motor antigo gravava estado dentro do projeto; dois escritores no mesmo arquivo quebraram o login no mesh (AP-14). |
| 7 | **Site:** `https = "redirect" \| "both" \| "off"`, padrão `redirect`. | A app-c usa `LOCAL_SITE_URL` em `http://`; só o redirecionamento forçado daria loop ou conteúdo misto. |
| 8 | **Escrita fora do projeto:** pelo tipo `json`, com merge por chave. Duas fontes na mesma chave param o `install`. | O `auth.json` global do Composer recebe chaves de mais de uma fonte. |
| 9 | **Composer `auth.json`:** `http-basic` no cofre do time, `github-oauth` no pessoal. | O `http-basic` é dos hosts pagos que o time usa; o `github-oauth` é token pessoal. |
| 10 | **Forge e Cloudflare:** no cofre pessoal na migração. | — |
| 11 | **TablePlus:** `library.json` como `file` em modo `once` no cofre pessoal. Só cria o arquivo e nunca sobrescreve os campos locais da máquina (`DatabasePath`, `TlsKeyPaths`, `Recently*`). O merge e a reexportação não são portados. | Copiar o arquivo inteiro sobrescreveria os campos locais de cada máquina. |
| 12 | **`codex/config.toml`:** `files` em modo `once` com template por SO. | O Codex reescreve seções do arquivo, e ele traz caminhos de outro SO. |
| 13 | **CA local:** gerada em Go (`crypto/x509`), sem mkcert. | A CA cabe em poucas centenas de linhas de `crypto/x509`, e a última release do mkcert é antiga. |
| 14 | **Catálogo de shell:** as ferramentas que o mesh instala hoje, inclusive forgit, dust, duf, gping, xh, sd e procs. tmux e herdr: opcionais, fora do padrão. | O plano v1 omitia ferramentas que o mesh instala. |
| 15 | **Referência a estudar antes do M1:** Lerd (Go, clone do Herd para Linux e WSL; roda o PHP em Podman). | É o concorrente direto mais próximo. O devstack não adota o Podman (decisão 3: tudo no host). |

## Como é verificado

- Cada linha vira teste no cartão que a implementa: 3 e 4 no `resolve` (D12, D30, D31); 5 e 6 no `state` (D12); 7 nos templates de site (D32, prova A13 item 7); 8 e 9 no cofre (D20, D42); 13 no provider `ca` (D13); 2 no `profile.lock` (D50); 14 no catálogo da workstation (D51); 10, 11 e 12 na migração do repositório pessoal (D52).
- A linha 6 ganha o lint de dono único do estado (AP-14), que ainda não existe ([0008](0008-estado-do-host.md)).
- Mudar uma linha exige ADR novo que substitua este, e o caminho `docs/adr/` é de governança: o verificador da `main` exige a aprovação assinada do operador.

## Consequências

- Os cartões de funcionalidade não reabrem estas escolhas.
- O motivo fica registrado ao lado de cada uma; quem quiser mudar sabe o que precisa refutar.
- Várias linhas só têm efeito em marcos adiante: 4 e 7 no M3; 8 e 9 do M2 em diante; 2, 10, 11, 12 e 14 no M5. Até lá, são compromisso registrado.

## Alternativas descartadas

- **Deixar cada escolha para o cartão que a implementa:** é a arquitetura depois das funcionalidades (AP-8).
- **Espalhar as linhas pelos ADRs de cada área:** os ADRs de cofre, site, worker e `files` só nascem na abertura dos marcos; a lista ficaria sem dono até lá.
