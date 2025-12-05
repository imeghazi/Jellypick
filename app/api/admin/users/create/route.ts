import { NextResponse } from "next/server";
import { getServerSession } from "next-auth"; // Changement v4
import { authOptions } from "@/app/api/auth/[...nextauth]/route"; // Import des options
import { prisma } from "@/lib/prisma";
import argon2 from "argon2";
import { z } from "zod";
import crypto from "crypto";

function generatePassword(length = 16) {
    const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*()_+";
    return Array.from(crypto.randomFillSync(new Uint32Array(length)))
        .map((x) => chars[x % chars.length])
        .join("");
}

const createUserSchema = z.object({
    username: z.string().min(3),
    name: z.string().optional(),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions); // Changement v4
        // @ts-ignore
        if (!session?.user?.isAdmin)
            return NextResponse.json({ error: "Interdit" }, { status: 403 });

        const body = await req.json();
        const { username, name } = createUserSchema.parse(body);

        const existing = await prisma.user.findUnique({ where: { username } });
        if (existing) return NextResponse.json({ error: "Username déjà pris" }, { status: 400 });

        const rawPassword = generatePassword();
        const hashedPassword = await argon2.hash(rawPassword);

        await prisma.user.create({
            data: {
                username,
                password: hashedPassword,
                isAdmin: false,
                name: name || username, // Fallback name
            },
        });

        return NextResponse.json({ username, password: rawPassword });
    } catch (error) {
        return NextResponse.json({ error: "Erreur serveur" }, { status: 500 });
    }
}