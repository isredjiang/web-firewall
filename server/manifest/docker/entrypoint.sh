#!/bin/sh
set -eu

mkdir -p /web-firewall/manifest/config
for file in config.yaml db.sqlite3; do
    if [ ! -e "/web-firewall/manifest/config/$file" ]; then
        cp -n "/web-firewall/default-config/$file" "/web-firewall/manifest/config/$file"
    fi
done

exec /web-firewall/server "$@"
