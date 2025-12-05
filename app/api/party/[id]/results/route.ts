import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";

export async function GET(
    request: Request,
    { params }: { params: Promise<{ id: string }> } // Next.js 15 style
) {
    const { id } = await params;

    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.id) return NextResponse.json({ error: "Non autorisé" }, { status: 401 });

        const party = await prisma.party.findUnique({
            where: { id },
            select: {
                status: true,
                proposals: {
                    include: {
                        vetos: true,
                        user: { select: { username: true } },
                    },
                },
                rankings: { select: { movieId: true, rank: true } },
                participants: {
                    // @ts-ignore
                    where: { id: session.user.id },
                    select: { id: true },
                },
            },
        });

        if (!party) return NextResponse.json({ error: "Soirée introuvable" }, { status: 404 });

        // @ts-ignore
        const isAdmin = session.user.isAdmin === true;
        if (!isAdmin && party.participants.length === 0) {
            return NextResponse.json({ error: "Accès refusé" }, { status: 403 });
        }

        const validMovies = party.proposals.filter((m) => m.vetos.length === 0);
        const vetoedMovies = party.proposals.filter((m) => m.vetos.length > 0);
        const N = validMovies.length;

        const scores: Record<string, number> = {};
        party.proposals.forEach((m) => (scores[m.id] = 0));

        for (const vote of party.rankings) {
            if (
                scores[vote.movieId] !== undefined &&
                !party.proposals.find((m) => m.id === vote.movieId)?.vetos.length
            ) {
                const points = N - (vote.rank - 1);
                scores[vote.movieId] += points;
            }
        }

        const formatMovie = (m: any) => ({
            id: m.id,
            title: m.title,
            posterPath: m.posterPath,
            submittedBy: m.user.username,
            score: scores[m.id],
            isVetoed: m.vetos.length > 0,
        });

        const validResults = validMovies.map(formatMovie).sort((a, b) => b.score - a.score);
        const vetoedResults = vetoedMovies.map(formatMovie);

        return NextResponse.json([...validResults, ...vetoedResults]);
    } catch (error) {
        return NextResponse.json({ error: "Erreur serveur" }, { status: 500 });
    }
}