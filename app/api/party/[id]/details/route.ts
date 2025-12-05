import { NextResponse } from "next/server";
import { prisma } from "@/lib/prisma";

export async function GET(
    request: Request,
    { params }: { params: Promise<{ id: string }> }
) {
    const { id } = await params;

    try {
        const party = await prisma.party.findUnique({
            where: { id },
            include: {
                creator: { select: { username: true } },
                participants: { select: { username: true } },
                proposals: {
                    include: {
                        vetos: true,
                        user: { select: { username: true } },
                    },
                },
                rankings: true,
            },
        });

        if (!party) return NextResponse.json({ error: "404" }, { status: 404 });

        // 1. Calcul des Résultats (Copie de l'ancienne logique)
        const validMovies = party.proposals.filter((m) => m.vetos.length === 0);
        const N = validMovies.length;
        const scores: Record<string, number> = {};
        validMovies.forEach((m) => (scores[m.id] = 0));

        party.rankings.forEach((vote) => {
            if (scores[vote.movieId] !== undefined) {
                scores[vote.movieId] += N - (vote.rank - 1);
            }
        });

        const ranking = validMovies
            .map((movie) => ({
                id: movie.id,
                title: movie.title,
                posterPath: movie.posterPath,
                submittedBy: movie.user.username,
                score: scores[movie.id],
            }))
            .sort((a, b) => b.score - a.score);

        // 2. Renvoi des infos complètes
        return NextResponse.json({
            startDate: party.startDate,
            endDate: party.endDate, // Assure-toi que ce champ existe dans ton schema (nullable)
            creator: party.creator?.username || "Inconnu",
            participants: party.participants.map((p) => p.username),
            ranking,
        });
    } catch (error) {
        return NextResponse.json({ error: "Erreur" }, { status: 500 });
    }
}
