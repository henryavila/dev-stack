# Programa awk do scripts/check-limits.sh (medida de linhas e de funções
# PowerShell; as funções .sh vêm do shfmt). Lê o arquivo no stdin, com
# -v KIND=go|sh|ps1|awk e -v MAXF=<limite de corpo>, e escreve um registro por
# linha, separado por tab: L<n> (linhas), R<linha> (primeira com CR sem
# LF), G (gerado), F<linha><corpo><nome>, N<linha> (forma não
# reconhecida) e, no PowerShell, S<linha> ($( em string), Q<linha> (aspas
# tipográficas), B<linha> (chave sem par), H<linha> (# colado em token) e
# C<linha> (class, workflow ou configuration). As regras estão no cabeçalho do check-limits.sh.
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
      if (line[i] ~ /^\/\/ Code generated .* DO NOT EDIT\.$/) print "G"
      break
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
