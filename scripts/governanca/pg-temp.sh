#!/usr/bin/env bash
# PostgreSQL temporário, com TLS e dois usuários (app e migrador), para testes de integração e ensaio de migração.
# Não usa sudo, não lê .env e não toca no banco do dono. Só dados sintéticos: aceita conexão local sem senha.
#
#   pg-temp.sh start  <pasta> <projeto>   sobe e grava <pasta>/env.sh com as URLs
#   pg-temp.sh schema <pasta>             imprime o schema, para comparar antes e depois da migração
#   pg-temp.sh stop   <pasta>             desliga e apaga os dados
set -euo pipefail

uso() { sed -n '2,8p' "$0" >&2; exit 2; }
[ $# -ge 2 ] || uso
acao=$1
bin=$(ls -d /usr/lib/postgresql/*/bin 2>/dev/null | sort -V | tail -1 || true)
[ -n "$bin" ] || bin=$(dirname "$(command -v initdb || true)" 2>/dev/null)
[ -x "$bin/initdb" ] || { echo "PostgreSQL não encontrado (falta o initdb)" >&2; exit 1; }

case $acao in
start)
  [ $# -eq 3 ] || uso
  p=$(printf %s "$3" | tr 'A-Z-' 'a-z_')
  [[ $p =~ ^[a-z][a-z0-9_]{0,40}$ ]] || { echo "nome de projeto inválido: $3" >&2; exit 2; }
  mkdir -p "$2"; d=$(cd "$2" && pwd)
  [ ! -e "$d/pg-temp" ] || { echo "$d/pg-temp já existe: rode stop antes" >&2; exit 1; }
  umask 077; mkdir "$d/pg-temp"; cd "$d/pg-temp"
  sock=$(mktemp -d /tmp/pgt.XXXXXX)   # caminho curto: socket Unix aceita só cerca de 100 caracteres
  echo "$sock" > sock; echo "$p" > nome
  porta=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])'); echo "$porta" > porta
  ec="-newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes"
  openssl req -x509 $ec -keyout ca.key -out root.crt -days 3 -subj /CN=ca-temporaria 2>/dev/null
  openssl req $ec -keyout server.key -out server.csr -subj /CN=localhost 2>/dev/null
  echo "subjectAltName=DNS:localhost,IP:127.0.0.1" > san.ext
  openssl x509 -req -in server.csr -CA root.crt -CAkey ca.key -CAcreateserial -out server.crt -days 3 -extfile san.ext 2>/dev/null
  rm ca.key
  "$bin/initdb" -D dados -U tmpadmin -A trust -E UTF8 --locale=C.UTF-8 >/dev/null
  cat >> dados/postgresql.conf <<C
port=$porta
listen_addresses='127.0.0.1'
unix_socket_directories='$sock'
ssl=on
ssl_cert_file='$d/pg-temp/server.crt'
ssl_key_file='$d/pg-temp/server.key'
ssl_min_protocol_version='TLSv1.3'
C
  "$bin/pg_ctl" -D dados -l servidor.txt -w start >/dev/null
  psql() { "$bin/psql" -X -q -h "$sock" -p "$porta" -U tmpadmin -v ON_ERROR_STOP=1 "$@"; }
  psql postgres -c "CREATE ROLE ${p}_migrator LOGIN" -c "CREATE ROLE ${p}_app LOGIN" \
    -c "ALTER ROLE ${p}_app SET search_path=$p" -c "ALTER ROLE ${p}_migrator SET search_path=$p" \
    -c "CREATE DATABASE ${p}_test OWNER ${p}_migrator"
  psql "${p}_test" -c "REVOKE ALL ON DATABASE ${p}_test FROM PUBLIC" -c "GRANT CONNECT ON DATABASE ${p}_test TO ${p}_app" \
    -c "REVOKE CREATE ON SCHEMA public FROM PUBLIC" -c "CREATE SCHEMA $p AUTHORIZATION ${p}_migrator" -c "GRANT USAGE ON SCHEMA $p TO ${p}_app"
  cat > "$d/env.sh" <<C
export PGTEMP_APP_URL='postgres://${p}_app@localhost:$porta/${p}_test?sslmode=verify-full&sslrootcert=$d/pg-temp/root.crt'
export PGTEMP_MIGRATE_URL='postgres://${p}_migrator@localhost:$porta/${p}_test?sslmode=verify-full&sslrootcert=$d/pg-temp/root.crt'
C
  echo "pronto: . $d/env.sh (PGTEMP_APP_URL e PGTEMP_MIGRATE_URL)" ;;
schema)
  d=$(cd "$2/pg-temp" && pwd)
  # as linhas \restrict e \unrestrict mudam a cada execução
  "$bin/pg_dump" -h "$(cat "$d/sock")" -p "$(cat "$d/porta")" -U tmpadmin --schema-only "$(cat "$d/nome")_test" | grep -v '^\\' ;;
stop)
  d=$(cd "$2/pg-temp" && pwd)
  [ -f "$d/dados/PG_VERSION" ] || { echo "$d não parece um banco criado por este script" >&2; exit 1; }
  "$bin/pg_ctl" -D "$d/dados" -m fast stop >/dev/null || true
  [ ! -f "$d/dados/postmaster.pid" ] || { echo "o banco não desligou; nada foi apagado" >&2; exit 1; }
  sock=$(cat "$d/sock"); rmdir "$sock" 2>/dev/null || true
  rm -rf "$d"; rm -f "$2/env.sh"; echo "desligado e apagado" ;;
*) uso ;;
esac
