#!/usr/bin/env bash
# ClamAV para testes e para a demonstração. Não usa sudo e não toca no serviço do computador.
# Usa o programa instalado. Sem ele, baixa os pacotes do Ubuntu, conferidos pelo apt, e só os extrai em ~/.cache.
#
#   clamav.sh start <pasta> minima    só reconhece o EICAR: rápido e com pouca memória, para os testes
#   clamav.sh start <pasta> oficial   assinaturas oficiais, atualizadas a cada início: cerca de 1 GB de memória
#   clamav.sh stop  <pasta>           desliga; as assinaturas baixadas ficam
# start grava <pasta>/env.sh com PCT_ANTIVIRUS.
set -euo pipefail
uso() { sed -n '2,9p' "$0" >&2; exit 2; }
[ $# -ge 2 ] || uso
conf="$(cd "$(dirname "$0")/../.." && pwd)/implantacao/clamd.conf"
raiz="${XDG_CACHE_HOME:-$HOME/.cache}/pct-ferramentas/clamav"

programa() { # imprime o caminho do programa pedido
  if command -v "$1" >/dev/null; then command -v "$1"; return; fi
  if [ ! -f "$raiz/pronto" ]; then
    echo "baixando o ClamAV dos repositórios do Ubuntu..." >&2
    mkdir -p "${raiz%/*}"; local t; t=$(mktemp -d "${raiz%/*}/clamav.XXXXXX")
    (cd "$t" && apt-get download clamav-base clamav-daemon clamav-freshclam libclamav12 libmspack0t64 >/dev/null 2>&1 && for p in *.deb; do dpkg-deb -x "$p" raiz; done && touch raiz/pronto) \
      || { rm -rf "${t:?}"; echo "não deu para baixar. Instale: sudo apt install clamav-daemon clamav-freshclam" >&2; exit 1; }
    mv -T "$t/raiz" "$raiz" 2>/dev/null || [ -f "$raiz/pronto" ]; rm -rf "${t:?}" # outro teste pode ter baixado ao mesmo tempo
  fi
  ls "$raiz/usr/sbin/$1" "$raiz/usr/bin/$1" 2>/dev/null | head -1 || true
}
com_pacote() { # roda o programa com as bibliotecas e os certificados extraídos, quando for o caso
  case "$1" in
  "$raiz"/*) export CVD_CERTS_DIR="$raiz/etc/clamav/certs"; LD_LIBRARY_PATH=$(echo "$raiz"/usr/lib/*-linux-gnu); export LD_LIBRARY_PATH ;;
  esac
  exec setsid "$@" # continua no ar quando o terminal fecha
}

case $1 in
start)
  [ $# -eq 3 ] || uso
  mkdir -p "$2"; d=$(cd "$2" && pwd)
  [ ! -e "$d/pid" ] || { echo "$d/pid já existe: rode stop antes" >&2; exit 1; }
  umask 077; clamd=$(programa clamd); [ -n "$clamd" ]; mkdir -p "$d/base-$3" "$d/tmp"
  case $3 in
  minima) printf 'Teste.EICAR:0:*:%s\n' "$(printf '%s%s%s' 'X5O!P%@AP[4\PZX54(P^)7CC)7}$' 'EICAR-STANDARD-' 'ANTIVIRUS-TEST-FILE!$H+H*' | od -An -tx1 | tr -d ' \n')" > "$d/base-$3/teste.ndb" ;;
  oficial)
    printf 'DatabaseDirectory %s\nDatabaseMirror database.clamav.net\nForeground yes\n' "$d/base-$3" > "$d/freshclam.conf"
    fresh=$(programa freshclam)
    (com_pacote "$fresh" --config-file="$d/freshclam.conf") > "$d/freshclam.txt" 2>&1 || { [ -e "$d/base-$3/daily.cvd" ] || [ -e "$d/base-$3/daily.cld" ]; } || { tail -3 "$d/freshclam.txt" >&2; exit 1; } ;;
  *) uso ;;
  esac
  sock=$(mktemp -d /tmp/clt.XXXXXX)   # caminho curto: socket Unix aceita só cerca de 100 caracteres
  { cat "$conf"; printf 'Foreground yes\nLocalSocket %s\nLocalSocketMode 600\nDatabaseDirectory %s\nTemporaryDirectory %s\n' "$sock/s" "$d/base-$3" "$d/tmp"; } > "$d/clamd.conf"
  (com_pacote "$clamd" -c "$d/clamd.conf") > "$d/clamd.txt" 2>&1 < /dev/null &
  p=$!; echo "$p $sock" > "$d/pid"
  for _ in $(seq 240); do [ -S "$sock/s" ] && break; kill -0 "$p" 2>/dev/null || break; sleep 0.25; done
  [ -S "$sock/s" ] || { tail -3 "$d/clamd.txt" >&2; "$0" stop "$d"; exit 1; }
  echo "export PCT_ANTIVIRUS='unix:$sock/s'" > "$d/env.sh" ;;
stop)
  d=$(cd "$2" && pwd); [ -f "$d/pid" ] || exit 0
  read -r p sock < "$d/pid"
  if tr '\0' ' ' < "/proc/$p/cmdline" 2>/dev/null | grep -qF -- "-c $d/clamd.conf"; then # só o processo que este script iniciou
    kill "$p"; for _ in $(seq 100); do [ -d "/proc/$p" ] || break; sleep 0.1; done
  fi
  rm -f "${d:?}/pid" "${d:?}/env.sh"
  if [[ $sock == /tmp/clt.* ]]; then rm -f "${sock:?}/s"; rmdir "$sock" 2>/dev/null || true; fi ;;
*) uso ;;
esac
