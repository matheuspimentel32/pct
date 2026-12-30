#!/usr/bin/env bash
# Tudo o que precisa passar antes de um commit: formatação, build, lint, testes com banco real, vulnerabilidades e segredos.
# As partes independentes rodam ao mesmo tempo, cada pacote de teste com seu próprio PostgreSQL temporário.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOFLAGS=-mod=readonly
FERR="${XDG_CACHE_HOME:-$HOME/.cache}/pct-ferramentas"
instalar() { [ -x "$FERR/$1-$3" ] || { GOFLAGS= GOBIN="$FERR/tmp" GOTOOLCHAIN=go1.26.12 go install "$2@$3" && mv "$FERR/tmp/$1" "$FERR/$1-$3"; }; }
instalar staticcheck honnef.co/go/tools/cmd/staticcheck v0.8.2
instalar govulncheck golang.org/x/vuln/cmd/govulncheck v1.10.0
tmp=$(mktemp -d)
fim() { scripts/governanca/clamav.sh stop "$tmp/clamav" >/dev/null 2>&1 || true; for d in "$tmp"/pg-*; do [ -d "$d" ] && scripts/governanca/pg-temp.sh stop "$d" >/dev/null 2>&1 || true; done; rm -rf "$tmp"; }
trap fim EXIT

f=$(gofmt -l cmd internal); [ -z "$f" ] || { echo "gofmt: $f"; exit 1; }
go build ./... && go vet ./...

testar() { # pacote, rótulo e, se dividido, a expressão com os testes desta parte; cada parte tem banco próprio
  local d="$tmp/pg-$2" s="$tmp/testes-$2.txt"; mkdir "$d"
  scripts/governanca/pg-temp.sh start "$d" pct >/dev/null; . "$d/env.sh"
  export PCT_TESTE_DB_URL="$PGTEMP_APP_URL" PCT_TESTE_MIGRAR_DB_URL="$PGTEMP_MIGRATE_URL" PCT_TESTE_SCHEMA="$PWD/scripts/governanca/pg-temp.sh schema $d"
  go test -count=1 ${RACE:+-race} -v -run "${3:-.}" "$1" >"$s" 2>&1 || { grep -E '^\s*(--- FAIL|FAIL|panic)|_test\.go:|DATA RACE' "$s" | head -60; return 1; }
  if grep -q -- '--- SKIP' "$s"; then echo "teste pulado não conta:"; grep -- '--- SKIP' "$s"; return 1; fi
  echo "$(grep -c -- '^--- PASS' "$s") testes passaram"
}
# um ClamAV de verdade, que só reconhece o EICAR: conferência do protocolo e dos limites de implantacao/clamd.conf
mkdir "$tmp/clamav"; scripts/governanca/clamav.sh start "$tmp/clamav" minima; . "$tmp/clamav/env.sh"; export PCT_TESTE_ANTIVIRUS="$PCT_ANTIVIRUS"
nomes=(); pids=()
rodar() { local n=$1; shift; ( "$@" ) >"$tmp/$n.txt" 2>&1 & nomes+=("$n"); pids+=($!); }
rodar lint "$FERR/staticcheck-v0.8.2" ./...
rodar vulnerabilidades "$FERR/govulncheck-v1.10.0" ./...
rodar segredos bash -c 'gitleaks detect --no-banner --redact --log-level warn && gitleaks protect --staged --no-banner --redact --log-level warn'
for p in $(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./...); do
  if [ "${p##*/}" = web ]; then # o maior pacote é dividido em partes
    for i in 0 1 2 3; do
      r=$(go test -list . "$p" | awk -v i=$i '/^Test/ && n++%4==i {printf "%s%s", s, $1; s="|"}')
      rodar "teste-web-$((i+1))" testar "$p" "web-$i" "^($r)\$"
    done
  else rodar "teste-${p##*/}" testar "$p" "${p##*/}"; fi
done
ruim=0
for i in "${!pids[@]}"; do
  if wait "${pids[$i]}"; then echo "ok    ${nomes[$i]}: $(tail -1 "$tmp/${nomes[$i]}.txt")"; else ruim=1; echo "FALHA ${nomes[$i]}"; tail -60 "$tmp/${nomes[$i]}.txt"; fi
done
[ $ruim = 0 ] && echo "tudo certo" || exit 1
