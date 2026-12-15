# Linhas acrescentadas (want=+) ou removidas (want=-) de um patch -U0 lido do
# stdin, sem o sinal. Cabeçalhos ("+++", "---") ficam de fora: só contam as
# linhas depois de um "@@".
# Uso: git diff -U0 ... | awk -v want=+ -f patch-lines.awk
/^diff --git / { h = 0; next }
/^@@ / { h = 1; next }
h && substr($0, 1, 1) == want { print substr($0, 2) }
