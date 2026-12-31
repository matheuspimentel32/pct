#!/usr/bin/env bash
# Sobe o PCT neste computador, com PostgreSQL próprio. O banco nasce só com a conta root.
# Tudo fica em .dados/, fora do repositório. Não usa sudo e não toca em outro PostgreSQL.
#
#   scripts/local.sh             compila e sobe (ou atualiza e sobe de novo); abra http://localhost:8090
#   scripts/local.sh parar       desliga, sem apagar nada
#   scripts/local.sh root        gera uma senha provisória para a conta root, se você perdeu a sua
#   scripts/local.sh ensaio      faz backup, restaura em outro banco e compara
#   scripts/local.sh apagar      desliga e apaga os dados locais
#
# O ClamAV sobe junto, com as assinaturas oficiais: usa cerca de 1 GB de memória. PCT_LOCAL_ANTIVIRUS=minima usa uma base que só reconhece o EICAR.
# PCT_LOCAL_ATAQUE=1 é só para scripts/ataque-web.py: cria pessoas fictícias e um Entra ID de mentira numa cópia descartável, nunca em .dados/.
set -euo pipefail
cd "$(dirname "$0")/.."
D="${PCT_LOCAL_DADOS:-$PWD/.dados}"
PORTA="${PCT_LOCAL_PORTA:-8090}"; PORTA_SIM="${PCT_LOCAL_PORTA_SIM:-8091}"; PORTA_PG="${PCT_LOCAL_PORTA_PG:-55490}"
NOME="${PCT_LOCAL_NOME:-localhost}" # o cookie vale por nome, não por porta: duas cópias em uso ao mesmo tempo precisam de nomes diferentes
bin=$(ls -d /usr/lib/postgresql/*/bin 2>/dev/null | sort -V | tail -1 || true)
[ -x "$bin/initdb" ] || { echo "PostgreSQL não encontrado (falta o initdb)" >&2; exit 1; }
umask 077
ATAQUE=""; if [ -n "${PCT_LOCAL_ATAQUE:-}" ] || [ -f "$D/semeado" ]; then ATAQUE=1; fi
sem_ficticios() { # pessoa fictícia só entra em cópia descartável
  [ -n "$ATAQUE" ] || return 0
  if [ "$(realpath -m "$D")" = "$(realpath -m "$PWD/.dados")" ] || [ "$PORTA" = 8090 ]; then echo "pessoas fictícias só em cópia descartável, com PCT_LOCAL_DADOS e portas próprias. Se .dados/ é de uma versão antiga: scripts/local.sh apagar" >&2; exit 1; fi
}

sql() { PGPASSFILE="$D/pgpass" "$bin/psql" -X -q -w -v ON_ERROR_STOP=1 "host=localhost port=$(cat "$D/pg/porta") user=pct_local dbname=$1 sslmode=verify-full sslrootcert=$D/tls/root.crt" "${@:2}"; }
aleatoria() { openssl rand -hex 24; }
banco_ligado() { [ -f "$D/pg/dados/PG_VERSION" ] && "$bin/pg_ctl" -D "$D/pg/dados" status >/dev/null 2>&1; }

parar_programa() { # só mata o processo se ele for mesmo o programa que este script iniciou
  local f="$D/$1.pid" p
  [ -f "$f" ] || return 0
  p=$(cat "$f")
  if [ "$(readlink "/proc/$p/exe" 2>/dev/null | sed 's/ (deleted)$//')" = "$D/bin/$1" ]; then
    kill "$p"; for _ in $(seq 100); do [ -d "/proc/$p" ] || break; sleep 0.2; done
    [ ! -d "/proc/$p" ] || { echo "$1 não desligou" >&2; exit 1; }
  fi
  rm -f "$f"
}
parar() { parar_programa pct; parar_programa simulador; if [ -d "$D/clamav" ]; then scripts/governanca/clamav.sh stop "$D/clamav"; fi; if banco_ligado; then "$bin/pg_ctl" -D "$D/pg/dados" -m fast -w stop >/dev/null; fi; }

certificado() { # refeito quando falta menos de um dia para vencer
  openssl x509 -checkend 86400 -noout -in "$D/tls/server.crt" >/dev/null 2>&1 && return 0
  mkdir -p "$D/tls"; ( cd "$D/tls"
    openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout ca.key -out root.crt -days 90 -subj /CN=pct-local 2>/dev/null
    openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout server.key -out server.csr -subj /CN=localhost 2>/dev/null
    echo "subjectAltName=DNS:localhost,IP:127.0.0.1" > san.ext
    openssl x509 -req -in server.csr -CA root.crt -CAkey ca.key -CAcreateserial -out server.crt -days 90 -extfile san.ext 2>/dev/null
    rm -f ca.key server.csr san.ext root.srl )
}

criar_banco() {
  local dono app mig
  dono=$(aleatoria); app=$(aleatoria); mig=$(aleatoria)
  mkdir -p "$D/pg"
  "$bin/initdb" -D "$D/pg/dados" -U pct_local -A scram-sha-256 --pwfile=<(echo "$dono") -E UTF8 --locale=C.UTF-8 >/dev/null
  cat >> "$D/pg/dados/postgresql.conf" <<C
port=$PORTA_PG
listen_addresses='127.0.0.1'
unix_socket_directories=''
ssl=on
ssl_cert_file='$D/tls/server.crt'
ssl_key_file='$D/tls/server.key'
ssl_min_protocol_version='TLSv1.3'
C
  printf 'local all all reject\nhostssl all all 127.0.0.1/32 scram-sha-256\n' > "$D/pg/dados/pg_hba.conf"
  echo "$PORTA_PG" > "$D/pg/porta"
  echo "localhost:*:*:pct_local:$dono" > "$D/pgpass"
  "$bin/pg_ctl" -D "$D/pg/dados" -l "$D/pg/servidor.txt" -w start >/dev/null
  sql postgres <<C
CREATE ROLE pct_migrator LOGIN PASSWORD '$mig';
CREATE ROLE pct_app LOGIN PASSWORD '$app';
CREATE DATABASE pct OWNER pct_migrator;
C
  sql pct <<C
REVOKE ALL ON DATABASE pct FROM PUBLIC;
GRANT CONNECT ON DATABASE pct TO pct_app;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
CREATE SCHEMA pct AUTHORIZATION pct_migrator;
GRANT USAGE ON SCHEMA pct TO pct_app;
C
  local fim="@localhost:$PORTA_PG/pct?sslmode=verify-full&sslrootcert=$D/tls/root.crt"
  cat > "$D/local.env" <<C
export PCT_AMBIENTE=teste
export PCT_DB_URL='postgres://pct_app:$app$fim'
export PCT_MIGRAR_DB_URL='postgres://pct_migrator:$mig$fim'
export PCT_CHAVE='$(openssl rand -base64 32)'
export PCT_ARQUIVOS='$D/arquivos'
export PCT_SIMULADOR_SEGREDO='$(aleatoria)'
C
}

esperar() { for _ in $(seq 60); do curl -fsS -o /dev/null "http://127.0.0.1:$1" 2>/dev/null && return; sleep 0.25; done; }
subir() {
  sem_ficticios
  mkdir -p "$D/bin" "$D/arquivos"
  echo "compilando..."; CGO_ENABLED=0 go build -trimpath -o "$D/bin/novo/" ./cmd/pct
  [ -z "$ATAQUE" ] || CGO_ENABLED=0 go test -c -trimpath -o "$D/bin/novo/simulador" ./internal/demo
  parar
  mv "$D/bin/novo/"* "$D/bin/"; rmdir "$D/bin/novo"
  certificado
  if [ -f "$D/local.env" ]; then "$bin/pg_ctl" -D "$D/pg/dados" -l "$D/pg/servidor.txt" -w start >/dev/null
  elif [ -e "$D/pg/dados" ]; then echo "a criação anterior do banco não terminou: rode scripts/local.sh apagar" >&2; exit 1
  else criar_banco; fi
  # shellcheck disable=SC1091
  . "$D/local.env"
  export PCT_ENDERECO="127.0.0.1:$PORTA" PCT_URL="http://$NOME:$PORTA"
  [ -z "$ATAQUE" ] || export PCT_SIMULADOR_ENDERECO="127.0.0.1:$PORTA_SIM" PCT_ENTRA_URL="http://localhost:$PORTA_SIM" PCT_GRAPH_URL="http://localhost:$PORTA_SIM"
  "$D/bin/pct" migrar
  # sem o antivírus o PCT funciona, mas recusa todo arquivo
  echo "preparando o antivírus (na primeira vez, baixa cerca de 110 MB: pode levar alguns minutos)..."; if scripts/governanca/clamav.sh start "$D/clamav" "${PCT_LOCAL_ANTIVIRUS:-oficial}"; then . "$D/clamav/env.sh"; else echo "sem antivírus: os envios de arquivo serão recusados" >&2; fi
  if [ -n "$ATAQUE" ]; then
    [ -f "$D/semeado" ] || { PCT_SIMULADOR_SEM_SSO="${PCT_LOCAL_SEM_SSO:-}" "$D/bin/simulador" semear; echo "${PCT_LOCAL_SEM_SSO:+sem-sso}" > "$D/semeado"; echo "dados fictícios gravados"; }
    # cada programa recebe só o que usa
    env -u PCT_MIGRAR_DB_URL -u PCT_DB_URL -u PCT_CHAVE -u PCT_ANTIVIRUS setsid "$D/bin/simulador" servir >"$D/simulador.txt" 2>&1 < /dev/null & echo $! > "$D/simulador.pid"
    esperar "$PORTA_SIM/"
  fi
  env -u PCT_MIGRAR_DB_URL -u PCT_SIMULADOR_SEGREDO setsid "$D/bin/pct" servir >"$D/pct.txt" 2>&1 < /dev/null & echo $! > "$D/pct.pid"
  esperar "$PORTA/saude"
  curl -fsS -o /dev/null "http://127.0.0.1:$PORTA/saude" || { echo "não subiu:" >&2; tail -5 "$D/pct.txt" >&2; exit 1; }
  cat <<C

PCT no ar: http://$NOME:$PORTA
  Conta root: usuário root e senha root, com troca obrigatória no primeiro acesso
  Perdeu a senha da root: scripts/local.sh root     Desligar: scripts/local.sh parar
C
}

contar() { # linhas e conteúdo de cada tabela, para comparar dois bancos
  sql "$1" -At -c "SELECT format('SELECT %L, count(*), md5(coalesce(string_agg(x::text, chr(10) ORDER BY x::text),'''')) FROM pct.%I x', tablename, tablename) FROM pg_tables WHERE schemaname='pct' ORDER BY 1" | sed 's/$/;/' | sql "$1" -At
}
ensaio() {
  banco_ligado || { echo "suba antes: scripts/local.sh" >&2; exit 1; }
  local t; t=$(mktemp -d "$D/ensaio.XXXX"); local con="host=localhost port=$(cat "$D/pg/porta") user=pct_local sslmode=verify-full sslrootcert=$D/tls/root.crt"
  export PGPASSFILE="$D/pgpass"
  trap 'sql postgres -c "DROP DATABASE IF EXISTS pct_ensaio" || true; rm -rf "'"$t"'"' EXIT
  # o banco vem antes dos arquivos: um arquivo a mais não atrapalha, um a menos quebraria a tela
  "$bin/pg_dump" -Fc -d "$con dbname=pct" -f "$t/pct.dump"; tar -C "$D" -cf "$t/arquivos.tar" arquivos
  sql postgres -c "SET client_min_messages=warning" -c "DROP DATABASE IF EXISTS pct_ensaio" -c "CREATE DATABASE pct_ensaio OWNER pct_migrator"
  "$bin/pg_restore" --exit-on-error -d "$con dbname=pct_ensaio" "$t/pct.dump"
  sql pct_ensaio -c "DELETE FROM pct.sessoes" # sessão de backup não pode voltar a valer
  contar pct | grep -v '^sessoes|' > "$t/a"; contar pct_ensaio | grep -v '^sessoes|' > "$t/b"
  diff "$t/a" "$t/b" >/dev/null || { echo "diferença entre original e restaurado (algo foi gravado durante o ensaio?):"; diff "$t/a" "$t/b" | cut -d'|' -f1,2; exit 1; }
  mkdir "$t/volta"; tar -C "$t/volta" -xf "$t/arquivos.tar"
  local n=0 chave sha
  while IFS='|' read -r chave sha; do
    [ "$(sha256sum "$t/volta/arquivos/$chave" | cut -d' ' -f1)" = "$sha" ] || { echo "arquivo diferente: $chave"; exit 1; }; n=$((n+1))
  done < <(sql pct_ensaio -At -c "SELECT chave, encode(sha256,'hex') FROM pct.arquivos WHERE removido_em IS NULL")
  echo "restauração conferida: $(wc -l < "$t/a") tabelas, $(awk -F'|' '{s+=$2} END {print s}' "$t/a") linhas e $n arquivos iguais aos originais"
}

case "${1:-subir}" in
subir) subir ;;
parar) parar; echo "desligado" ;;
root)
  # shellcheck disable=SC1091
  . "$D/local.env"; "$D/bin/pct" root ;;
ensaio) ensaio ;;
apagar)
  [ -d "$D/pg" ] || { echo "nada a apagar"; exit 0; }
  read -rp "Apagar os dados locais em $D? Digite apagar: " r; [ "$r" = apagar ] || { echo "nada foi apagado"; exit 1; }
  parar; rm -rf "$D/pg" "$D/tls" "$D/bin" "$D/arquivos" "$D/clamav" "$D/local.env" "$D/pgpass" "$D/semeado" "$D/pct.txt" "$D/simulador.txt"; echo "apagado" ;;
*) sed -n '2,13p' "$0" >&2; exit 2 ;;
esac
