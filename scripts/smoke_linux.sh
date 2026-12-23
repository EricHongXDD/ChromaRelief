#!/usr/bin/env bash
# 测试进程独占虚拟显示器，结束时只回收本次启动的进程。
set -euo pipefail
program="$1"
"$program" &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
for ((i=0; i<60; i++)); do
  kill -0 "$pid"
  if xdotool search --onlyvisible --name '^ChromaRelief$' > /dev/null; then
    sleep 2
    kill -0 "$pid"
    echo "ChromaRelief window ready"
    exit 0
  fi
  sleep 0.5
done
echo "No ChromaRelief window found" >&2
exit 1
