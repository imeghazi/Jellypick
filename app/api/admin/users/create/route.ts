import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import argon2 from "argon2";
import { z } from "zod";
import crypto from "crypto";

// Fonction utilitaire pour générer un mot de passe
function generatePassword(length = 16) {
    const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*()_+";
    return Array.from(crypto.randomFillSync(new Uint32Array(length)))
        .map((x) => chars[x % chars.length])
        .join("");
}

// Schéma de validation
const createUserSchema = z.object({
    username: z.string().min(3, "Le pseudo doit faire au moins 3 caractères"),
    name: z.string().optional(),
    role: z.enum(["user", "creator", "admin"]).default("user"),
    password: z.string().min(6, "Le mot de passe doit faire au moins 6 caractères").optional().or(z.literal("")),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);

        // @ts-ignore
        const canCreate = session?.user?.isAdmin || session?.user?.canCreateUsers;

        if (!canCreate) {
            return NextResponse.json({ error: "Droit insuffisant." }, { status: 403 });
        }

        const body = await req.json();

        const validation = createUserSchema.safeParse(body);

        if (!validation.success) {
            return NextResponse.json(
                { error: validation.error.issues[0].message },
                { status: 400 }
            );
        }

        // On récupère les données validées depuis validation.data
        const { username, name, role, password } = validation.data;

        // Sécurité rôle
        // @ts-ignore
        if (!session.user.isAdmin && role !== "user") {
            return NextResponse.json({ error: "Vous ne pouvez créer que des utilisateurs simples." }, { status: 403 });
        }

        // Vérifier unicité
        const existing = await prisma.user.findUnique({ where: { username } });
        if (existing) {
            return NextResponse.json({ error: "Ce pseudo est déjà pris." }, { status: 400 });
        }

        // Logique mot de passe
        const rawPassword = password && password.length > 0 ? password : generatePassword();
        const hashedPassword = await argon2.hash(rawPassword);

        // Définition des droits
        const isAdmin = role === "admin";
        const canCreateUsers = role === "admin" || role === "creator";

        // Création en base
        await prisma.user.create({
            data: {
                username,
                password: hashedPassword,
                name: name || "",
                isAdmin,
                canCreateUsers
            },
        });

        // Succès
        return NextResponse.json({ username, password: rawPassword });

    } catch (error: any) {
        //console.error("Erreur API create user:", error);
        return NextResponse.json({ error: "Erreur serveur interne" }, { status: 500 });
    }
}