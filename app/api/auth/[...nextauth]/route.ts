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
  // Page de login personnalisée (optionnel, sinon page par défaut moche)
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
        console.log("Tentative de connexion pour:", credentials?.username);

        const parsed = z
          .object({
            username: z.string().min(3),
            password: z.string().min(6),
          })
          .safeParse(credentials);

        if (!parsed.success) {
          console.log("❌ Validation Zod échouée");
          return null;
        }

        const user = await prisma.user.findUnique({
          where: { username: parsed.data.username },
        });

        if (!user) {
          console.log("❌ Utilisateur introuvable en DB");
          return null;
        }

        // Vérification du mot de passe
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

        return {
          id: user.id,
          username: user.username,
          name: user.name,
          // @ts-ignore - isAdmin n'est pas dans le type par défaut
          isAdmin: user.isAdmin, 
        };
      },
    }),
  ],
  callbacks: {
    async jwt({ token, user }) {
      if (user) {
        token.id = user.id;
        // @ts-ignore
        token.isAdmin = user.isAdmin;
      }
      return token;
    },
    async session({ session, token }) {
      if (token && session.user) {
        // @ts-ignore
        session.user.id = token.id;
        // @ts-ignore
        session.user.isAdmin = token.isAdmin;
        // @ts-ignore
        session.user.username = token.username;
        // 
      }
      return session;
    },
  },
  secret: process.env.NEXTAUTH_SECRET, // Attention au nom de la variable
  debug: true, // Active les logs détaillés dans le terminal
};

const handler = NextAuth(authOptions);

export { handler as GET, handler as POST };