import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const statusSchema = z.object({
    partyId: z.string(),
    status: z.enum(["OPEN", "VETOING", "VOTING", "CLOSED"]),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.id) {
            return NextResponse.json({ error: "Interdit" }, { status: 403 });
        }

        const body = await req.json();
        const { partyId, status } = statusSchema.parse(body);

        // 1. Récupérer la soirée pour vérifier le propriétaire
        const party = await prisma.party.findUnique({
            where: { id: partyId },
            select: { creatorId: true }
        });

        if (!party) return NextResponse.json({ error: "Introuvable" }, { status: 404 });

        // 2. Vérifier si l'utilisateur est le créateur (ou un admin global)
        // @ts-ignore
        const isCreator = party.creatorId === session.user.id;
        // @ts-ignore
        const isAdmin = session.user.isAdmin === true;

        if (!isCreator && !isAdmin) {
             return NextResponse.json({ error: "Seul le créateur peut modifier le statut" }, { status: 403 });
        }

        await prisma.party.update({
            where: { id: partyId },
            data: { status },
        });

        return NextResponse.json({ success: true, status });
    } catch (error) {
        return NextResponse.json({ error: "Erreur statut" }, { status: 500 });
    }
}