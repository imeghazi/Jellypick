import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const createPartySchema = z.object({
    name: z.string().min(1),
    participantIds: z.array(z.string()),
    maxProposals: z.number().min(1).max(10).default(3),
    maxVetos: z.number().min(0).max(10).default(1),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.id) return NextResponse.json({ error: "Non autorisé" }, { status: 401 });

        const body = await req.json();
        const { name, participantIds, maxProposals, maxVetos } = createPartySchema.parse(body);

        // @ts-ignore
        const allParticipants = Array.from(new Set([...participantIds, session.user.id]));

        const newParty = await prisma.party.create({
            data: {
                name,
                startDate: new Date(),
                status: "OPEN",
                maxProposals,
                maxVetos,
                // @ts-ignore
                creatorId: session.user.id, // On lie la soirée à l'utilisateur connecté
                participants: {
                    connect: allParticipants.map((id) => ({ id })),
                },
            },
        });

        return NextResponse.json(newParty);
    } catch (error) {
        return NextResponse.json({ error: "Erreur création" }, { status: 500 });
    }
}