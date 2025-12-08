import NextAuth, { NextAuthOptions } from "next-auth";
import CredentialsProvider from "next-auth/providers/credentials";
import { PrismaAdapter } from "@next-auth/prisma-adapter";
import { prisma } from "@/lib/prisma";
import argon2 from "argon2";
import { z } from "zod";

export const authOptions: NextAuthOptions = {
  adapter: PrismaAdapter(prisma),
  session: {
    strategy: "jwt",
  },
  pages: {
    signIn: '/', // Redirige vers la home si non connecté
    error: '/',  // Redirige vers la home en cas d'erreur
  },
  providers: [
    CredentialsProvider({
      name: "credentials",
      credentials: {
        username: { label: "Username", type: "text" },
        password: { label: "Password", type: "password" },
      },
      async authorize(credentials) {
        // 1. Validation des entrées avec Zod
        const parsed = z.object({
          username: z.string().min(3),
          password: z.string().min(6),
        }).safeParse(credentials);

        if (!parsed.success) {
          console.log("❌ Validation Zod échouée");
          return null;
        }

        // 2. Recherche de l'utilisateur
        const user = await prisma.user.findUnique({
          where: { username: parsed.data.username },
        });

        if (!user) {
          console.log("❌ Utilisateur introuvable");
          return null;
        }

        // 3. Vérification du mot de passe
        try {
          const isValid = await argon2.verify(user.password, parsed.data.password);
          if (!isValid) {
            console.log("❌ Mot de passe invalide");
            return null;
          }
        } catch (e) {
          console.error("Erreur Argon2:", e);
          return null;
        }

        console.log("✅ Connexion réussie pour:", user.username);

        // 4. Retourner l'utilisateur AVEC les permissions
        return {
          id: user.id,
          username: user.username,
          name: user.name,
          // @ts-ignore
          isAdmin: user.isAdmin,
          // @ts-ignore
          canCreateUsers: user.canCreateUsers,
        };
      },
    }),
  ],
  callbacks: {
    // 1. Au login : On passe les infos de l'utilisateur vers le Token JWT
    async jwt({ token, user }) {
      if (user) {
        token.id = user.id;
        // @ts-ignore
        token.isAdmin = user.isAdmin;
        // @ts-ignore
        token.username = user.username;
        // @ts-ignore
        token.canCreateUsers = user.canCreateUsers;
      }
      return token;
    },
    // 2. À chaque requête : On passe les infos du Token vers la Session (utilisée par useSession)
    async session({ session, token }) {
      if (token && session.user) {
        // @ts-ignore
        session.user.id = token.id;
        // @ts-ignore
        session.user.isAdmin = token.isAdmin;
        // @ts-ignore
        session.user.username = token.username;
        // @ts-ignore
        session.user.canCreateUsers = token.canCreateUsers;
      }
      return session;
    },
  },
  secret: process.env.NEXTAUTH_SECRET,
  debug: process.env.NODE_ENV === "development",
};

const handler = NextAuth(authOptions);

export { handler as GET, handler as POST };