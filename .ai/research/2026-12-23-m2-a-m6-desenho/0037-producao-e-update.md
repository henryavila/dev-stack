# 0037. Perfil `prod` completo e `devstack update`

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Estende os ADRs [0007](0007-toml-schema-precedencia-e-locks.md) e [0030](0030-release-bootstrap-e-preflight.md).
- **Origem:** escopo v2, D41; A11 parte 3 e A16; D05-58 e D05-59. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Decisão

1. **Seções do `prod`:** `apt`, `php` (`binary_env`, `version`, `min_ext`, `extensions`), `services` (só `min` e `max`) e `tools` (lista de comandos que têm de rodar). `sites`, `workers`, `packs`, `vault`, `steps`, `doctor` e `runtimes` são erro.
2. **`php.binary_env`** é o nome de uma variável de ambiente, `^[A-Z][A-Z0-9_]*$`. O `cmd` a lê e passa o valor. Ausente, relativa ou não executável: `unverified`. O devstack roda `<bin> -n -r` só para a versão e `<bin> -r` com um texto fixo que imprime `phpversion("<ext>")` por extensão: nenhum arquivo do projeto é executado.
3. **`services` em produção** observa a versão pelo `dpkg-query` e, se não há pacote, sai `unverified`. Não confere se está de pé: o banco pode estar em outra máquina.
4. **`tools`:** `<nome> --version` com limite de 10 s, só nome simples, pelo PATH. Código diferente de 0 é `fail`.
5. **Sem registry e sem estado:** `check --project <pasta> --profile prod` não lê nem cria `~/.local/state/devstack` nem `Data`. O adaptador é sempre o `linux`, mesmo que o servidor tenha outra coisa.
6. **`devstack.lock` é obrigatório no `prod`,** e a versão do binário tem de ser a dele (M1-42).
7. **`devstack update [--project] [--devstack <versão>]`** reescreve o `.devstack/devstack.lock`:
   - versão e SHA-256 da release pedida ou, sem `--devstack`, da mais nova que cabe em `project.devstack`. Os hashes vêm do `SHA256SUMS` da release; o binário da plataforma atual é baixado e conferido contra ele;
   - seção `[runtimes]`: a maior versão de `mise ls-remote <runtime>` que cabe na faixa. Não use `mise latest`: medido em 2026-12-23, para uma versão que não existe (`node@99`) ele não imprime nada e sai 0. Lista vazia é erro. A partir daí o `install` usa a versão do lock, e fora da faixa é erro com a dica do `update`;
   - mostra a diferença e não aplica nada no host. Não faz commit.
8. **Exemplo para os projetos:** `docs/examples/laravel.toml` e `docs/examples/wordpress.toml`, com nomes neutros, carregados por um teste do `config`.

## Como é verificado

`prod_saudavel` e `prod_com_falha` (A16) num container **sem** o usuário `dono`, sem mise e sem estado: sai 0; tirado um pacote ou baixado o piso de uma extensão, sai 1 e diz qual. `prod_nao_roda_codigo` (A11 parte 3): `composer.json` com script, `.devstack/steps/x.sh` e um `php.ini` de usuário que gravariam um arquivo; nada é gravado.

## Consequências

- O deploy depende do lock no repositório do projeto. Sem ele, para.
- `update` precisa de rede; `check` e `install` com o lock, não.

## Alternativas descartadas

- **Procurar o PHP no servidor:** há vários, e o errado daria verde.
- **`install` atualizar o lock:** duas máquinas teriam versões diferentes sem ninguém ver.

## Em aberto

Nenhum item.
