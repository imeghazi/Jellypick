import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import argon2 from "argon2";
import { z } from "zod";

const updateSchema = z.object({
    name: z.string().optional(),
    password: z.string().min(6).optional().or(z.literal("")),
});

export async function PUT(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.id) return NextResponse.json({ error: "Non autorisé" }, { status: 401 });

        const body = await req.json();
        const { name, password } = updateSchema.parse(body);

        const dataToUpdate: any = {};
        if (name) dataToUpdate.name = name;
        if (password && password.length >= 6) {
            dataToUpdate.password = await argon2.hash(password);
        }

        await prisma.user.update({
            // @ts-ignore
            where: { id: session.user.id },
            data: dataToUpdate,
        });

        return NextResponse.json({ success: true });
    } catch (error) {
        return NextResponse.json({ error: "Erreur mise à jour" }, { status: 500 });
    }
}