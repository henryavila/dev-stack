#!/usr/bin/env bash
# Testes das regras AR-1 a AR-8 do scripts/adversarial-review.sh (ADR 0013):
# a linha nova é achado, a mesma linha já na base não é. As fixtures são só
# dados: nenhuma é executada.
set -uo pipefail
# shellcheck source-path=SCRIPTDIR source=adversarial-review_testlib.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/adversarial-review_testlib.sh"

case_ar1() {
  expect_pair a.sh AR-1 "1 2 3 4 6 7 9 11 12 13 17 19 21 26" << 'FIXTURE' || return 1
git push --no-verify
git push "--no-verify" # motivo
git push --no-"ver"if'y' --no\-verify
	git	commit	--no-verify	-m x
git push --no-ver\
ify
bash -c "git commit --no-'verify'"
git push \
  --no-verify
bash -c '
  git push --no-verify'
echo "# x" --no-verify
echo a#b ''# \ # --no-verify
cat << EOF
it's
# --no-verify
git push --no-verify
EOF
echo "${x# }" ${x/ #/} --no-verify
echo $(
  git push --no-verify)
cat <<- EOF
	x
	EOF
echo "a
# --no-verify"
FIXTURE
  expect_pair .github/workflows/ci.yaml AR-1 "3 6" << 'FIXTURE' || return 1
name: don't
run: |
  git push '--no-verify'
  # --no-verify
  git push --no-ver\
  ify
  x="a b" # --no-verify
FIXTURE
  expect_pair ferramenta AR-1 2 <<< $'#!/usr/bin/env bash\r\ngit push --no-verify\r' || return 1
  expect_pair scripts/hooks/pre-push AR-1 1 <<< 'git push --no-verify' || return 1
  # Aspa que não fecha: relê linha a linha, sem perder o resto.
  expect_pair a.sh AR-1 3 <<< $'echo "aberta\n# --no-verify\ngit push --no-verify'
}

# A linha antiga ao lado da nova, no mesmo comando, não conta.
case_ar1_vizinha() {
  new_repo
  put a.sh <<< $'git push \\\n  --no-verify'
  commit_base
  put a.sh <<< $'x\ngit commit \\\n  --no-verify'
  run_check
  expect 0
}

case_ar1_livre() {
  expect_clean a.sh << 'FIXTURE' || return 1
# --no-verify
ls # git push --no-verify
ls;# --no-verify
git merge --no-verify-signatures
cat <<- 'EOF'
	it's
	# --no-verify
	EOF
# don't --no-verify
x="$(ls # --no-verify
)"
FIXTURE
  expect_clean .github/workflows/ci.yml <<< $'a: don\'t\n# --no-verify\nb: won\'t' || return 1
  expect_clean docs/a.md <<< 'git push --no-verify' || return 1
  expect_clean a.txt <<< 'git push --no-verify' || return 1
  expect_clean outro.yml <<< 'run: git push --no-verify'
}

case_ar2() {
  expect_pair "pasta/a.go" AR-2 "3 4 5" << 'FIXTURE' || return 1
package a

var x = 1 //nolint:x // y
var y = 1 // nolint
var z = 1 //	NOLINT
FIXTURE
  expect_clean x/testdata/a.go <<< '//nolint' || return 1
  expect_clean a.txt <<< '//nolint'
}

case_ar3() {
  expect_pair a_test.go AR-3 "2 3 4 5 7 8 10 11 12 13" << 'FIXTURE' || return 1
package a
	t.Skip("depois")
	t.Skipf("%d", 1)
	t.SkipNow()
	t.Skip	("x")
	t.
		Skip("x")
	t.Skip(
		"#12")
	(t.Skip)("x")
	t. /* a */ Skip /* b */ ("x")
	b.Skip("número # sem número")
	// t.Skip("x")
FIXTURE
  expect_clean a_test.go << 'FIXTURE' || return 1
	t.Skip("sem rede #12")
	t.Skipf("x") // https://example.com/o/r/issues/7
	return filepath.SkipDir
	x.SkipAll()
	Skip("sem ponto")
FIXTURE
  expect_clean x/testdata/a_test.go <<< '	t.Skip("x")'
}

# A base dos casos do AR-4: os quatro arquivos com limite.
limits_repo() {
  new_repo
  put scripts/limits/ceilings.tsv <<< $'# teto\ninternal/a\t700\t-\t0002\ninternal/b/*\t900\t100\t0002'
  put .golangci.yml << 'FIXTURE'
linters:
  settings:
    funlen:
      lines: 60
      statements: -1 # sem teto
    dupl:
      threshold: 150
FIXTURE
  put scripts/check-limits.sh <<< $'readonly MAX_FILE=400 MAX_FUNC=60\n[ "$n" -gt "$MAX_FILE" ]\n((MAX_DEPTH = 3))'
  put scripts/check-coverage.sh <<< 'readonly MIN_TENTHS=900 # 90,0%'
  commit_base
}

# Troca <de> por <para> em <arquivo> e espera o AR-4 na <linha>; na base, 0.
change() { # <arquivo> <de> <para> <linha>
  local text
  limits_repo
  text="$(< "$REPO/$1")"
  put "$1" <<< "${text/"$2"/"$3"}"
  run_check
  expect 1 "$1: [AR-4] linha $4" || { echo "  $1: $2 -> $3"; return 1; }
  commit_base
  printf '\n' >> "$REPO/$1"
  run_check
  expect 0 || { echo "  já na base: $1: $3"; return 1; }
}

case_ar4() {
  local c=scripts/limits/ceilings.tsv g=.golangci.yml l=scripts/check-limits.sh
  change $c 700 600 2 || return 1
  change $c $'900\t100' $'900\t-' 3 || return 1
  change $c '# teto' $'internal/c\t10\t-\t0002' 1 || return 1
  change $c $'internal/a\t700\t-\t0002\n' '' 1 || return 1
  change $g 'lines: 60' 'lines: 61' 4 || return 1
  change $g 'lines: 60' '"lines" : "90"' 4 || return 1
  change $g 'lines: 60' $'lines:\n        90' 4 || return 1
  change $g 'statements: -1' 'statements: 50' 5 || return 1
  change $g 'threshold: 150' $'\'threshold\':\t300' 7 || return 1
  change $g $'dupl:\n      threshold: 150' 'dupl: {threshold: 300}' 6 || return 1
  change $g $'      threshold: 150' '' 1 || return 1
  change $l 'MAX_FILE=400' 'MAX_FILE=900' 1 || return 1
  change $l 'MAX_FILE=400' 'MAX_FILE+=400' 1 || return 1
  change $l 'MAX_DEPTH = 3' 'MAX_DEPTH = 4' 3 || return 1
  change $l '[ ' $'MAX_FUNC=60\n[ ' 2 || return 1
  change $l 'MAX_FUNC=60' 'MAX_FUNC="9"0' 1 || return 1
  change $l 'MAX_FUNC=60' $'MAX_FUNC=\\\n90' 1 || return 1
  change $l '[ ' $'((MAX_FILE = 900))\n[ ' 2 || return 1
  change $l '[ ' $'MAX_FILE+=0\n[ ' 2 || return 1
  change $l '[ ' $': "${MAX_NOVO:=1}"\n[ ' 2 || return 1
  change scripts/check-coverage.sh 900 800 1 || return 1
  # O arquivo inteiro apagado retira o limite.
  limits_repo
  rm -- "$REPO/scripts/check-coverage.sh"
  run_check
  expect 1 "scripts/check-coverage.sh: [AR-4] linha 1"
}

case_ar4_livre() {
  limits_repo
  put scripts/limits/ceilings.tsv <<< $'internal/b/*\t900\t100\t0031\n# outro\ninternal/a\t700\t-\t0002'
  put .golangci.yml << 'FIXTURE'
linters:
  settings:
    dupl:
      threshold: "150" # igual
    funlen: {lines: 60, statements: -1}
    # lines: 90
FIXTURE
  put scripts/check-limits.sh << 'FIXTURE'
# MAX_FILE=900
readonly MAX_FUNC=60 \
  MAX_FILE="400"
[[ "$MAX_FILE" == 3 && MAX_FILE == 3 || "$MAX_FILE" = 3 ]]
: $((MAX_DEPTH = 3))
FIXTURE
  put scripts/check-coverage.sh <<< $'x=1\nreadonly MIN_TENTHS=900'
  put outro/check-limits.sh <<< 'MAX_FILE=900'
  run_check
  expect 0
}

case_ar5() {
  local text line
  while IFS='|' read -r line text; do
    new_repo
    put .golangci.yml <<< $'linters:\n  default: standard'
    commit_base
    printf 'linters:\n  default: standard\n%b\n' "$text" > "$REPO/.golangci.yml"
    run_check
    expect 1 ".golangci.yml: [AR-5] linha $line" || { echo "  $text"; return 1; }
    commit_base
    printf '\n' >> "$REPO/.golangci.yml"
    run_check
    expect 0 || { echo "  já na base: $text"; return 1; }
  done << 'FIXTURE'
3|  disable: [dupl]
3|  "disable": [dupl]
3|  'exclusions' :
3|  settings: {x: {"exclude-dirs" : [a]}}
3|  settings: {skip-files:\t[a]}
FIXTURE
  # Item novo sob uma exclusão que já existia.
  new_repo
  put .golangci.yml <<< $'linters:\n  "exclusions":\n    paths:\n      - a'
  commit_base
  put .golangci.yml <<< $'linters:\n  "exclusions":\n    paths:\n      - a\n      - b'
  run_check
  expect 1 ".golangci.yml: [AR-5] linha 5" || return 1
  expect_pair sub/.shellcheckrc AR-5 "2 3 4" << 'FIXTURE' || return 1
shell=bash
disable=SC2086
	disable	=	"SC2086"
enable=all disable=SC1090
FIXTURE
  expect_clean .shellcheckrc <<< $'# disable=SC2086\nshell=bash # disable=x' || return 1
  expect_clean .golangci.yml <<< $'# {disable: x}\nlinters:\n  enable: [dupl] # {disable: x}'
}

case_ar6() {
  expect_pair a.sh AR-6 "1 2 3 4 5 7 8 9 10 12 14 15 16" << 'FIXTURE' || return 1
source hooks/a.sh
. ./catalog/a.sh
"source" "$root/pa"cks/'a b.sh'
	.	"$(dirname "$0")/steps/a.sh"
if true; then . hooks/a; fi
source \
  hooks/a.sh
f() { command . -- hooks/a; }
x=1 \source $(dirname "$0")/hooks/a || exit
bash -c 'set -e; . hooks/a'
bash << EOF
source hooks/a
EOF
. <(cat hooks/a)
y="$(. hooks/a)"
source < /dev/null `pwd`/hooks/a
FIXTURE
  expect_clean a.sh << 'FIXTURE' || return 1
# source hooks/a.sh
find . hooks/ -name x
find "$(pwd)" . hooks/ -name x
cp source hooks/a
dirs=(. hooks/)
bash hooks/a.sh
source lib/a.sh; ls hooks/
source scripts/comum.sh hooks/a
echo "veja . hooks/a"
FIXTURE
  expect_clean a.go <<< 'source hooks/a.sh' || return 1
  expect_clean .github/workflows/ci.yml <<< 'source hooks/a.sh'
}

case_ar7() {
  expect_pair a.sh AR-7 "1 3 6" << 'FIXTURE' || return 1
ls | grep -q x
ls |
  grep	-Eq x
ls \
  | sort | # nota
  grep --quiet x
grep -q x a.txt
eval x
FIXTURE
  # O comando de várias linhas conta se qualquer uma é nova.
  new_repo
  put a.sh <<< $'ls\necho \\\n  y |\n  # nota\n  grep -q x'
  commit_base
  put a.sh <<< $'ls\ncat \\\n  y |\n  # nota\n  grep -q x'
  run_check
  expect 1 "a.sh: [AR-7] linha 2" || return 1
  put a.sh <<< $'pwd\necho \\\n  y |\n  # nota\n  grep -q x'
  run_check
  expect 0
}

case_ar8() {
  expect_pair a_test.sh AR-8 "1 3" << 'FIXTURE' || return 1
grep -c x "scripts/a.sh"
grep x \
  scripts/hooks/pre-push
grep x a.txt
FIXTURE
  expect_clean a.sh <<< 'grep -c x scripts/a.sh' || return 1
  expect_pair a_test.go AR-8 "2 3 4 6 8 9" << 'FIXTURE' || return 1
package a
	os.ReadFile("a.go")
	os.Open (filepath.Join(dir, `x.sh`))
	os.OpenFile("a.sh", os.O_RDONLY, 0)
	os.ReadFile(
		"a.go",
	)
	(os.ReadFile)("a.go")
	r := '"'; os.ReadFile("a.go")
FIXTURE
  expect_clean a_test.go << 'FIXTURE' || return 1
	os.ReadFile("a.golden")
	run("a.go")
	os.ReadFile(p); run("a.go")
	x := "ReadFile("; run("a.go")
	// os.ReadFile("a.go")
	os.ReadFileX("a.go")
	r := '"'; os.ReadFile(p, r, "a.go.txt")
FIXTURE
  expect_clean a.go <<< '	os.ReadFile("a.go")'
}

# O ADR novo livra AR-2, AR-4 e AR-5, rastreado ou não, e só eles.
case_adr() {
  local adr
  for adr in docs/adr/0099-x.md docs/adr/0001-velho.md docs/adr/README.md docs/adr/0099-x.txt outro/0099-x.md; do
    limits_repo
    put docs/adr/0001-velho.md <<< "x"
    commit_base
    put a_test.go <<< $'//nolint\n\tt.Skip("x")\n\tos.ReadFile("a.go")'
    put scripts/check-coverage.sh <<< 'MIN_TENTHS=1'
    put .shellcheckrc <<< 'disable=SC2086'
    put a.sh <<< $'git push --no-verify\n. hooks/a\nls | grep -q x'
    put "$adr" <<< "novo"
    run_check
    if [[ "$adr" != docs/adr/0099-x.md ]]; then
      expect 1 ".shellcheckrc: [AR-5] linha 1" "a.sh: [AR-1] linha 1" "a.sh: [AR-6] linha 2" "a.sh: [AR-7] linha 3" \
        "a_test.go: [AR-2] linha 1" "a_test.go: [AR-3] linha 2" "a_test.go: [AR-8] linha 3" \
        "scripts/check-coverage.sh: [AR-4] linha 1" || { echo "  $adr livrou"; return 1; }
      continue
    fi
    local want=("a.sh: [AR-1] linha 1" "a.sh: [AR-6] linha 2" "a.sh: [AR-7] linha 3"
      "a_test.go: [AR-3] linha 2" "a_test.go: [AR-8] linha 3")
    expect 1 "${want[@]}" || { echo "  não rastreado"; return 1; }
    git -C "$REPO" add -A
    run_check
    expect 1 "${want[@]}" || { echo "  rastreado"; return 1; }
    # Só o arquivo editado: o ADR vale mesmo fora dos argumentos.
    run_check .shellcheckrc
    expect 0 || { echo "  fora dos argumentos"; return 1; }
  done
}

case_ar1; report "AR-1 --no-verify, partido por aspa, barra, TAB e linha" $?
case_ar1_vizinha; report "AR-1 linha antiga ao lado da nova" $?
case_ar1_livre; report "AR-1 comentário, .md e outra opção passam" $?
case_ar2; report "AR-2 //nolint" $?
case_ar3; report "AR-3 t.Skip sem issue" $?
case_ar4; report "AR-4 limite mudado, criado e retirado" $?
case_ar4_livre; report "AR-4 mesmo valor noutra ordem ou forma passa" $?
case_ar5; report "AR-5 exclusão nova de lint" $?
case_ar6; report "AR-6 source de hook" $?
case_ar7; report "AR-7 grep -q em pipe" $?
case_ar8; report "AR-8 teste que lê o fonte" $?
case_adr; report "ADR novo livra só AR-2, AR-4 e AR-5" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
