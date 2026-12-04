#!/usr/bin/env bash
set -euo pipefail

DIR="$(cd "$(dirname "$0")" && pwd)"
if [[ -f "$DIR/.env" ]]; then
  set -a
  # shellcheck disable=SC1091
  source "$DIR/.env"
  set +a
fi
BIN="$DIR/antigravity-mobile"
PORT="${PORT:-3847}"
PID_FILE="/tmp/zerog.pid"
LOG_FILE="/tmp/zerog.log"
TAILSCALE_URL="${ZEROG_TAILSCALE_URL:-https://<your-device>.<your-tailnet>.ts.net/}"

usage() {
  cat <<EOF
Kullanım: ./start_zerog.sh <komut>

Komutlar:
  start   | --start     ZeroG sunucusunu arka planda başlatır
  stop    | --stop      Çalışan ZeroG sunucusunu durdurur
  restart | --restart   ZeroG sunucusunu yeniden başlatır
  rebuild | --rebuild   Go binary'yi yeniden derler ve yeniden başlatır
  status  | --status    Çalışma durumunu ve port bilgisini gösterir
  logs    | --logs      Canlı log çıktısını izler ($LOG_FILE)
EOF
}

get_pid() {
  if [[ -f "$PID_FILE" ]]; then
    local pid
    pid="$(cat "$PID_FILE" 2>/dev/null || true)"
    if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
      echo "$pid"
      return 0
    fi
  fi
  local port_pid
  port_pid="$(lsof -tiTCP:"$PORT" -sTCP:LISTEN 2>/dev/null | head -n 1 || true)"
  if [[ -n "$port_pid" ]]; then
    echo "$port_pid"
    return 0
  fi
  return 1
}

do_stop() {
  local pid=""
  if pid="$(get_pid)"; then
    echo "ZeroG durduruluyor (PID $pid)..."
    kill "$pid" 2>/dev/null || true
    for _ in $(seq 1 30); do
      if ! kill -0 "$pid" 2>/dev/null; then
        break
      fi
      sleep 0.1
    done
    if kill -0 "$pid" 2>/dev/null; then
      echo "Zorla sonlandırılıyor (SIGKILL)..."
      kill -9 "$pid" 2>/dev/null || true
    fi
    rm -f "$PID_FILE"
    echo "ZeroG durduruldu."
  else
    rm -f "$PID_FILE"
    echo "ZeroG zaten çalışmıyor."
  fi
}

do_start() {
  local pid=""
  if pid="$(get_pid)"; then
    echo "ZeroG zaten çalışıyor (PID $pid)."
    echo "  Yerel:     http://127.0.0.1:$PORT"
    echo "  Tailscale: $TAILSCALE_URL"
    return 0
  fi

  if [[ ! -x "$BIN" ]]; then
    echo "Binary bulunamadı, Go ile derleniyor..."
    (cd "$DIR" && go build -o "$BIN" .)
  fi

  cd "$DIR"
  PORT="$PORT" nohup "$BIN" >>"$LOG_FILE" 2>&1 </dev/null &
  local new_pid=$!
  echo "$new_pid" >"$PID_FILE"

  for _ in $(seq 1 20); do
    if lsof -tiTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; then
      echo "ZeroG başlatıldı (PID $new_pid)."
      echo "  Yerel:     http://127.0.0.1:$PORT"
      echo "  Tailscale: $TAILSCALE_URL"
      echo "  Log:       $LOG_FILE"
      return 0
    fi
    if ! kill -0 "$new_pid" 2>/dev/null; then
      echo "HATA: ZeroG başlatılamadı. Son loglar:"
      tail -n 10 "$LOG_FILE" 2>/dev/null || true
      rm -f "$PID_FILE"
      return 1
    fi
    sleep 0.1
  done

  echo "ZeroG başlatıldı (PID $new_pid), port kontrolü için './start_zerog.sh status' kullan."
}

do_status() {
  local pid=""
  if pid="$(get_pid)"; then
    echo "Durum:     ÇALIŞIYOR (PID $pid)"
    echo "Yerel:     http://127.0.0.1:$PORT"
    echo "Tailscale: $TAILSCALE_URL"
    echo "Log:       $LOG_FILE"
  else
    echo "Durum: DURDURULMUŞ (port $PORT boş)"
  fi
}

do_rebuild() {
  echo "Go binary derleniyor..."
  (cd "$DIR" && go vet ./... && go build -o "$BIN" .)
  do_stop
  do_start
}

cmd="${1:-status}"
case "$cmd" in
  start|--start)
    do_start
    ;;
  stop|--stop)
    do_stop
    ;;
  restart|--restart)
    do_stop
    do_start
    ;;
  rebuild|--rebuild)
    do_rebuild
    ;;
  status|--status)
    do_status
    ;;
  logs|--logs)
    touch "$LOG_FILE"
    tail -f "$LOG_FILE"
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    echo "Bilinmeyen komut: $cmd"
    echo ""
    usage
    exit 1
    ;;
esac
