# JellyPick 🧊

## JellyPick is a lightweight web application powered by **Next.js**, **Prisma**, **NextAuth** and **SQLite**.

## Features

- Next.js 16 application
- Prisma ORM with SQLite database

## Environment Variables

Create your configuration from example file:

```bash
cp .env.example .env.local
```

Example environment file:

```
DATABASE_URL="file:./db/dev.db"
ADMIN_USERNAME=admin
ADMIN_PASSWORD=admin123
PORT=3000
TMDB_API_KEY="abcde123"
NEXT_PUBLIC_ADMIN_EMAIL="john.doe@gmail.com"
NEXTAUTH_SECRET="abcde12345"
NEXTAUTH_URL="https://jellypick.myserver.com"
```

## Dev build

### Run in Local Development

```
npm install
cp .env.example .env.local
npx prisma db push # creates the SQLite database
npx prisma db seed # generates admin user if not existing
npm run dev
```

App url:
👉 http://localhost:3000

## Production build

### Run with Docker

Build and start:

```
docker compose up --build
```

### Without Docker

```
npm run build
npm run start
```
