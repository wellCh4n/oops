#!/bin/sh
set -e

CONFIG_ARGS=""
if [ -n "${OOPS_CONFIG:-}" ]; then
  CONFIG_ARGS="--config=${OOPS_CONFIG}"
elif [ -n "${SPRING_CONFIG_LOCATION:-}" ]; then
  CONFIG_ARGS="--config=${SPRING_CONFIG_LOCATION#file:}"
elif [ -f "/app/config/config.toml" ]; then
  CONFIG_ARGS="--config=/app/config/config.toml"
elif [ -f "/app/config/application.yml" ]; then
  CONFIG_ARGS="--config=/app/config/application.yml"
fi

BACKEND_PORT="${BACKEND_PORT:-8080}"
FRONTEND_PORT="${FRONTEND_PORT:-3000}"

if [ -f "/etc/nginx/conf.d/app.conf" ]; then
  sed -i "s/127\.0\.0\.1:8080/127.0.0.1:${BACKEND_PORT}/g; s/127\.0\.0\.1:3000/127.0.0.1:${FRONTEND_PORT}/g" /etc/nginx/conf.d/app.conf
fi

/app/oops ${CONFIG_ARGS} --port="${BACKEND_PORT}" &
BACK_PID=$!

cd /app/web
if [ ! -f "server.js" ]; then
  kill "$BACK_PID" 2>/dev/null || true
  exit 1
fi
PORT=${FRONTEND_PORT} HOSTNAME=0.0.0.0 INTERNAL_API_URL="http://127.0.0.1:${BACKEND_PORT}" node /app/web/server.js &
FRONT_PID=$!

nginx -g "daemon off;" &
NGINX_PID=$!

STOPPING=0
term() {
  STOPPING=1
  kill "$BACK_PID" "$FRONT_PID" "$NGINX_PID" 2>/dev/null || true
}
trap term INT TERM

while kill -0 "$BACK_PID" 2>/dev/null && kill -0 "$FRONT_PID" 2>/dev/null && kill -0 "$NGINX_PID" 2>/dev/null; do
  sleep 1
done

if [ "$STOPPING" -eq 1 ]; then
  wait "$BACK_PID" 2>/dev/null || true
  wait "$FRONT_PID" 2>/dev/null || true
  wait "$NGINX_PID" 2>/dev/null || true
  exit 0
fi

if ! kill -0 "$BACK_PID" 2>/dev/null; then
  kill "$FRONT_PID" "$NGINX_PID" 2>/dev/null || true
  wait "$FRONT_PID" 2>/dev/null || true
  wait "$NGINX_PID" 2>/dev/null || true
  exit 1
fi

if ! kill -0 "$FRONT_PID" 2>/dev/null; then
  kill "$BACK_PID" "$NGINX_PID" 2>/dev/null || true
  wait "$BACK_PID" 2>/dev/null || true
  wait "$NGINX_PID" 2>/dev/null || true
  exit 1
fi

if ! kill -0 "$NGINX_PID" 2>/dev/null; then
  kill "$BACK_PID" "$FRONT_PID" 2>/dev/null || true
  wait "$BACK_PID" 2>/dev/null || true
  wait "$FRONT_PID" 2>/dev/null || true
  exit 1
fi
