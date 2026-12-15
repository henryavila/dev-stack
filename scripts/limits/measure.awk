# Programa awk do scripts/check-limits.sh (medida de linhas e de funções
# PowerShell; as funções .sh vêm do shfmt). Lê o arquivo no stdin, com
# -v KIND=go|sh|ps1|awk e -v MAXF=<limite de corpo>, e escreve um registro por
# linha, separado por tab: L<n> (linhas), R<linha> (primeira com CR sem
# LF), G (gerado), F<linha><corpo><nome>, N<linha> (forma não
# reconhecida) e, no PowerShell, S<linha> ($( em string), Q<linha> (aspas
# tipográficas), B<linha> (chave sem par), H<linha> (# colado em token) e
# C<linha> (class, workflow ou configuration). No Go, escreve também
# E<linha>: o cabeçalho de gerado num comentário antes do package, fora da
# primeira linha útil ou nela com recuo (D05-32). As outras regras estão no cabeçalho do
# check-limits.sh; as da função PowerShell, abaixo.
#
# Função PowerShell (tokenização simples, sem parser):
#   - strings '...' e "..." (com crase de escape), here-strings @'...'@ e
#     @"..."@, comentários # e <# ... #> viram brancos antes de contar chaves;
#   - definição: `function` ou `filter` (sem caixa) no começo da linha ou
#     depois de ; { } | & (, seguido de nome, `(...)` opcional na mesma linha
#     e `{`; a função vai até a `}` que fecha essa `{` (pares de chaves);
#   - `function` ou `filter` sem nome válido, sem `{` na mesma linha ou com
#     parâmetros em várias linhas: achado "forma não reconhecida";
#   - o que a tokenização não sabe medir é achado, nunca passa: `}` sem par e
#     `{` que sobra no fim ("chaves desbalanceadas"), `$(` em string de aspas
#     duplas ou here-string @"..."@ ("subexpressão em string"), aspas
#     tipográficas “ ” ‘ ’ „ ‚ ‛ fora de comentário ("aspas tipográficas");
#   - `class`, `workflow` e `configuration` (sem caixa) no começo de instrução
#     ou depois de atributo (`[DscResource()] class X {`) são achado "forma
#     não reconhecida": os métodos de class e o corpo de workflow e
#     configuration não são medidos (escolhida a opção mais simples; medir
#     métodos pede parser);
#   - `#` ou `<#` só abre comentário no começo da linha ou depois de branco,
#     ; , = | & ( ) { }; colado no fim de outro token (`a#b` não é
#     comentário, `$a#b` é) é achado "# colado em token": a tokenização não
#     sabe qual dos dois e a chave seguinte poderia sumir da conta;
#   - drive function: `$function:Nome = {` e `${function:Nome} = {` (a `{` na
#     mesma linha) são função, medida como as outras; ler o drive
#     (`$function:Nome`, `Test-Path function:Nome`) não define nada; escrever
#     de outro jeito (atribuição sem `{`, `+=`, `Set-Item` ou `New-Item`, ou
#     os apelidos si e ni, com `function:`) é "forma não reconhecida".
#   Limite conhecido: `function:` dentro de string (`Set-Item "function:X"`)
#   não é visto.
NR == 1 { sub(/^\357\273\277/, "") }
{ sub(/\r$/, ""); if (!cr && index($0, "\r")) cr = NR; line[NR] = $0 }
END {
  printf "L\t%d\n", NR
  if (cr) printf "R\t%d\n", cr
  n = "[A-Za-z_][A-Za-z0-9_:.@-]*"
  if (KIND == "sh" || KIND == "awk") exit
  if (KIND == "go") {
    for (i = 1; i <= NR; i++) {
      if (line[i] ~ /^[ \t]*$/ || line[i] ~ /^\/\/go:build/) continue
      if (line[i] ~ /^\/\/ Code generated .* DO NOT EDIT\.$/) { print "G"; exit }
      break
    }
    # D05-32: fora da forma exata (acima), o cabeçalho num comentário antes
    # do package (o Go o vê e o funlen pula o arquivo) é achado E. Percorre
    # só comentário e branco; bk diz se a linha começa dentro de /* */, e o
    # package dentro de comentário não para a busca.
    bk = 0
    for (i = 1; i <= NR; i++) {
      s = line[i]; code = ""
      while (s != "") {
        if (bk) { p = index(s, "*/"); if (!p) break; bk = 0; s = substr(s, p + 2); continue }
        p = index(s, "/*"); q = index(s, "//")
        if (q && (!p || q < p)) { code = code substr(s, 1, q - 1); break }
        if (!p) { code = code s; break }
        code = code substr(s, 1, p - 1) " "; bk = 1; s = substr(s, p + 2)
      }
      if (code ~ /[^ \t]/) break
      if (line[i] ~ /\/\/ Code generated .* DO NOT EDIT\.$/) { printf "E\t%d\n", i; break }
    }
  } else {
    # PowerShell 1: código sem string nem comentário. st: 0 código,
    # 1 '...', 2 "...", 3 <#...#>, 4 @'...'@, 5 @"..."@.
    st = 0
    for (i = 1; i <= NR; i++) {
      s = line[i]; out = ""; j = 1
      if (st == 4 || st == 5) {
        if (substr(s, 1, 2) != (st == 4 ? "'@" : "\"@")) {
          if (st == 5 && index(s, "$(")) subx[i] = 1
          if (s ~ /\342\200[\230\231\232\233\234\235\236]/) tq[i] = 1
          code[i] = ""; continue
        }
        st = 0; out = "  "; j = 3
      }
      while (j <= length(s)) {
        c = substr(s, j, 1); c2 = substr(s, j, 2)
        if (st != 3 && substr(s, j, 3) ~ /^\342\200[\230\231\232\233\234\235\236]$/) tq[i] = 1
        if (st == 3) { if (c2 == "#>") { st = 0; out = out "  "; j += 2 } else { out = out " "; j++ }; continue }
        if (st == 1) { if (c == "'") st = 0; out = out " "; j++; continue }
        if (st == 2) {
          if (c == "`") { out = out "  "; j += 2; continue }
          if (c2 == "$(") subx[i] = 1
          if (c == "\"") st = 0
          out = out " "; j++; continue
        }
        # `#` só abre comentário no começo de um token; colado no fim de
        # outro (`a#b`, `$a#b`, `'x'#`) a tokenização não sabe e acusa.
        if ((c == "#" || c2 == "<#") && j > 1 && substr(s, j - 1, 1) !~ /[ \t;,=|&(){}]/) hc[i] = 1
        if (c2 == "<#") { st = 3; out = out "  "; j += 2; continue }
        if (c == "#") break
        if ((c2 == "@'" || c2 == "@\"") && substr(s, j + 2) ~ /^[ \t]*$/) { st = (c2 == "@'") ? 4 : 5; break }
        if (c == "`") { out = out "  "; j += 2; continue }
        if (c == "'") st = 1
        else if (c == "\"") st = 2
        out = out ((st == 0) ? c : " "); j++
      }
      code[i] = out
    }
    # PowerShell 2: pares de chaves; shut[linha, coluna da {] = linha da }.
    sp = 0
    for (i = 1; i <= NR; i++) {
      for (j = 1; j <= length(code[i]); j++) {
        c = substr(code[i], j, 1)
        if (c == "{") { sp++; si[sp] = i; sj[sp] = j }
        else if (c == "}" && sp > 0) { shut[si[sp], sj[sp]] = i; sp-- }
        else if (c == "}") unb[i] = 1
      }
    }
    for (k = 1; k <= sp; k++) unb[si[k]] = 1
    # PowerShell 3: definições, em qualquer ponto da linha.
    for (i = 1; i <= NR; i++) {
      if (i in subx) printf "S\t%d\n", i
      if (i in tq) printf "Q\t%d\n", i
      if (i in unb) printf "B\t%d\n", i
      if (i in hc) printf "H\t%d\n", i
      low = tolower(code[i]); off = 0
      if (low ~ /(^|[];{}|&(])[ \t]*(class|workflow|configuration)([ \t]|$)/) printf "C\t%d\n", i
      while (match(substr(low, off + 1), /(^|[;{}|&(])[ \t]*(function|filter)([ \t]|$)/)) {
        p = off + RSTART + RLENGTH
        off = p - 1
        r = substr(code[i], p)
        match(r, /^[ \t]*/); p += RLENGTH; r = substr(code[i], p)
        if (!match(r, "^" n)) { printf "N\t%d\n", i; continue }
        name = substr(r, 1, RLENGTH); p += RLENGTH
        match(substr(code[i], p), /^[ \t]*/); p += RLENGTH
        if (substr(code[i], p, 1) == "(") {
          depth = 0
          for (q = p; q <= length(code[i]); q++) {
            c = substr(code[i], q, 1)
            if (c == "(") depth++
            else if (c == ")" && --depth == 0) break
          }
          if (depth != 0) { printf "N\t%d\n", i; continue }
          p = q + 1
          match(substr(code[i], p), /^[ \t]*/); p += RLENGTH
        }
        if (substr(code[i], p, 1) != "{") { printf "N\t%d\n", i; continue }
        if (!((i, p) in shut)) continue
        if (shut[i, p] - i - 1 > MAXF) printf "F\t%d\t%d\t%s\n", i, shut[i, p] - i - 1, name
      }
      # Drive function:. `$function:Nome = {` e `${function:Nome} = {` são
      # função; ler o drive (`$function:Nome`, Test-Path function:Nome) não
      # define nada; outra escrita (atribuição sem `{`, `+=`, Set-Item ou
      # New-Item com function:) é forma não reconhecida.
      off = 0
      while (match(substr(low, off + 1), /function:/)) {
        p = off + RSTART; off = p + 8
        if (p > 1 && substr(low, p - 1, 1) ~ /[a-z0-9_-]/) continue
        r = substr(code[i], p + 9)
        if (p > 2 && substr(low, p - 2, 2) == "${" && match(r, /^[^}]+}/)) name = substr(r, 1, RLENGTH - 1)
        else if (p > 1 && substr(low, p - 1, 1) == "$" && match(r, "^" n)) name = substr(r, 1, RLENGTH)
        else {
          # Sem `$`, só Set-Item ou New-Item (si, ni) escrevem no drive.
          if (substr(low, 1, p - 1) ~ /(^|[;{}|&(])[ \t]*(set-item|new-item|si|ni)[ \t]/) printf "N\t%d\n", i
          continue
        }
        q = p + 9 + RLENGTH; r = substr(code[i], q)
        if (!match(r, /^[ \t]*[-+*\/%]?=/)) continue
        if (!match(r, /^[ \t]*=[ \t]*[{]/)) { printf "N\t%d\n", i; continue }
        q += RLENGTH - 1
        if ((i, q) in shut && shut[i, q] - i - 1 > MAXF) printf "F\t%d\t%d\t%s\n", i, shut[i, q] - i - 1, name
      }
    }
  }
}
