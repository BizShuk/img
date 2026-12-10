#!/bin/sh
#
# run:setup 設定前置作業 (冪等): ~/.config/img/ 與 tmp/config 連結.
# 不安裝軟體, 不啟動服務; 已存在的設定檔不覆寫.

set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CONF="$HOME/.config/img"
EXAMPLE="$ROOT/config/example"

mkdir -p "$CONF/logs"
chmod 700 "$CONF"

[ -f "$CONF/settings.json" ] || cp "$EXAMPLE/settings.example.json" "$CONF/settings.json"
[ -f "$CONF/.env" ] || cp "$EXAMPLE/.env.example" "$CONF/.env"
chmod 600 "$CONF/.env"

mkdir -p "$ROOT/tmp"
ln -sfn "$CONF" "$ROOT/tmp/config"
