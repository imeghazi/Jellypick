import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const vetoSchema = z.object({
    movieId: z.string(),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.id) return NextResponse.json({ error: "Non autorisé" }, { status: 401 });

        const body = await req.json();
        const { movieId } = vetoSchema.parse(body);

        const movie = await prisma.movieProposal.findUnique({
            where: { id: movieId },
            include: { party: true },
        });

        if (!movie) return NextResponse.json({ error: "Film introuvable" }, { status: 404 });

        if (movie.party.status !== "VETOING") {
            return NextResponse.json({ error: "Pas la phase de veto" }, { status: 400 });
        }

        const partyId = movie.partyId;
        // @ts-ignore
        const userId = session.user.id;
        const maxVetos = movie.party.maxVetos;

        const userVetos = await prisma.veto.findMany({ where: { partyId, userId } });

        // CAS ANNULATION
        const existing = userVetos.find((v) => v.movieId === movieId);
        if (existing) {
            await prisma.veto.delete({ where: { id: existing.id } });
            return NextResponse.json({ success: true, message: "Retiré" });
        }

        // CAS AJOUT
        if (userVetos.length >= maxVetos) {
            if (maxVetos === 1) {
                await prisma.$transaction(async (tx) => {
                    await tx.veto.deleteMany({ where: { partyId, userId } });
                    await tx.veto.create({ data: { userId, movieId, partyId } });
                });
                return NextResponse.json({ success: true, message: "Remplacé" });
            } else {
                return NextResponse.json({ error: "Limite atteinte" }, { status: 400 });
            }
        }

        await prisma.veto.create({ data: { userId, movieId, partyId } });
        return NextResponse.json({ success: true });
    } catch (error) {
        return NextResponse.json({ error: "Erreur serveur" }, { status: 500 });
    }
}