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
                creator: { select: { username: true, name: true } },
                participants: { select: { username: true, name: true } },
                proposals: {
                    include: {
                        vetos: {
                            include: {
                                user: { select: { username: true, name: true } } // 👈 ajout
                            }
                        },
                        user: { select: { username: true, name: true } },
                    },
                },
                rankings: true,
            },
        });

        if (!party) return NextResponse.json({ error: "404" }, { status: 404 });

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
                submittedBy: {
                    username: movie.user.username,
                    name: movie.user.name
                },
                score: scores[movie.id],
            }))
            .sort((a, b) => b.score - a.score);

        const vetoedMovies = party.proposals
            .filter((m) => m.vetos.length > 0)
            .map((movie) => ({
                id: movie.id,
                title: movie.title,
                posterPath: movie.posterPath,
                submittedBy: {
                    username: movie.user.username,
                    name: movie.user.name,
                },
                vetoedBy: movie.vetos.map((v) => ({
                    username: v.user.username,
                    name: v.user.name,
                })),
            }));

        return NextResponse.json({
            startDate: party.startDate,
            endDate: party.endDate,
            creator: party.creator
                ? { username: party.creator.username, name: party.creator.name }
                : { username: "Inconnu", name: null },
            participants: party.participants.map((p) => ({
                username: p.username,
                name: p.name
            })),
            ranking,
            vetoedMovies
        });
    } catch (error) {
        console.error(error);
        return NextResponse.json({ error: "Erreur" }, { status: 500 });
    }
}