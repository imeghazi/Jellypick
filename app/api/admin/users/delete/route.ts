import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const deleteSchema = z.object({
    userId: z.string(),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        const requesterIsAdmin = session?.user?.isAdmin === true;
        // @ts-ignore
        const requesterIsMod = session?.user?.canCreateUsers === true;

        if (!requesterIsAdmin && !requesterIsMod) {
            return NextResponse.json({ error: "Interdit" }, { status: 403 });
        }

        const body = await req.json();
        const { userId } = deleteSchema.parse(body);

        // @ts-ignore
        if (userId === session.user.id) {
            return NextResponse.json({ error: "Impossible de supprimer son propre compte" }, { status: 400 });
        }

        const targetUser = await prisma.user.findUnique({
            where: { id: userId },
            select: { isAdmin: true, canCreateUsers: true }
        });

        if (!targetUser) {
            return NextResponse.json({ error: "Utilisateur introuvable" }, { status: 404 });
        }


        if (!requesterIsAdmin) {
            if (targetUser.isAdmin) {
                return NextResponse.json({ error: "Un modérateur ne peut pas supprimer un Admin." }, { status: 403 });
            }
            if (targetUser.canCreateUsers) {
                return NextResponse.json({ error: "Un modérateur ne peut pas supprimer un autre Modérateur." }, { status: 403 });
            }
        }

        await prisma.user.delete({
            where: { id: userId },
        });

        return NextResponse.json({ success: true });
    } catch (error) {
        return NextResponse.json({ error: "Erreur suppression" }, { status: 500 });
    }
}