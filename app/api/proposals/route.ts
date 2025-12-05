import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const proposalSchema = z.object({
    tmdbId: z.number(),
    title: z.string(),
    posterPath: z.string().nullable().optional(),
    partyId: z.string(),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.id) return NextResponse.json({ error: "Non autorisé" }, { status: 401 });

        const body = await req.json();
        const { tmdbId, title, posterPath, partyId } = proposalSchema.parse(body);

        const party = await prisma.party.findUnique({
            where: { id: partyId },
            include: {
                participants: true,
                // @ts-ignore
                proposals: { where: { userId: session.user.id } },
            },
        });

        if (!party) return NextResponse.json({ error: "Soirée introuvable" }, { status: 404 });

        if (party.status !== "OPEN") {
            return NextResponse.json({ error: "Session close" }, { status: 400 });
        }

        // @ts-ignore
        const isAdmin = session.user.isAdmin === true;
        // @ts-ignore
        const isParticipant = party.participants.some((p) => p.id === session.user.id);

        if (!isParticipant && !isAdmin) {
            return NextResponse.json({ error: "Non invité" }, { status: 403 });
        }

        const existing = await prisma.movieProposal.findUnique({
            where: {
                partyId_tmdbId: { partyId, tmdbId },
            },
        });

        if (existing) return NextResponse.json({ error: "Déjà ajouté" }, { status: 409 });

        if (party.proposals.length >= party.maxProposals) {
            return NextResponse.json({ error: "Limite atteinte" }, { status: 400 });
        }

        await prisma.movieProposal.create({
            data: {
                tmdbId,
                title,
                posterPath: posterPath || null,
                // @ts-ignore
                userId: session.user.id,
                partyId,
            },
        });

        return NextResponse.json({ success: true });
    } catch (error) {
        return NextResponse.json({ error: "Erreur serveur" }, { status: 500 });
    }
}