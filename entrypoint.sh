#!/bin/sh
set -e

PUID=${PUID:-1000}
PGID=${PGID:-1000}

echo "--> Configuration utilisateur : PUID ${PUID} / PGID ${PGID}"

groupmod -o -g "$PGID" node
usermod -o -u "$PUID" node

mkdir -p /data
mkdir -p /app/db


echo "--> Application des permissions sur /data..."
chown -R node:node /data
chown -R node:node /app/db
chmod -R 775 /app/db

exec su-exec node "$@"