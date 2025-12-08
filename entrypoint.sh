#!/bin/sh
set -e

# Récupération des IDs (Défaut 1000:1000)
PUID=${PUID:-1000}
PGID=${PGID:-1000}

echo "--> Configuration utilisateur : PUID ${PUID} / PGID ${PGID}"

# Modification de l'utilisateur 'node' existant pour correspondre à ton host
groupmod -o -g "$PGID" node
usermod -o -u "$PUID" node

# Création du dossier de données s'il n'existe pas
mkdir -p /data

# Attribution des droits UNIQUEMENT sur le dossier de données (Rapide)
echo "--> Application des permissions sur /data..."
chown -R node:node /data

# On ne touche PAS à /app (trop long), car Node.js a juste besoin de lire les fichiers
# Les permissions par défaut (lecture pour tous) suffisent généralement.

# Lancement du script de démarrage en tant que l'utilisateur 'node'
exec su-exec node "$@"