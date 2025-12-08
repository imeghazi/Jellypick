#!/bin/sh
set -e

echo "🚀 Démarrage du conteneur..."
echo "📂 Base de données cible : $DATABASE_URL"

# 1. Creating DB
echo "📦 Prisma DB Push..."
npx prisma db push

# 2. Seeding
echo "🌱 Prisma DB Seed..."
npx prisma db seed

# 3. Launch
echo "⚡ Lancement de Next.js..."
node server.js