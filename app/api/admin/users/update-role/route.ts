import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const updateRoleSchema = z.object({
    userId: z.string(),
    role: z.enum(["admin", "creator", "user"]),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.isAdmin) {
            return NextResponse.json({ error: "Interdit" }, { status: 403 });
        }

        const body = await req.json();
        const { userId, role } = updateRoleSchema.parse(body);

        // @ts-ignore
        if (userId === session.user.id) {
            return NextResponse.json({ error: "Impossible de modifier son propre rôle ici." }, { status: 400 });
        }

        const isAdmin = role === "admin";
        const canCreateUsers = role === "admin" || role === "creator";

        await prisma.user.update({
            where: { id: userId },
            data: {
                isAdmin,
                canCreateUsers
            }
        });

        return NextResponse.json({ success: true });
    } catch (error) {
        return NextResponse.json({ error: "Erreur mise à jour" }, { status: 500 });
    }
}