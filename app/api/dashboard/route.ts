import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";

export async function GET() {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.id) return NextResponse.json({ error: "Non autorisé" }, { status: 401 });

        // @ts-ignore
        const isAdmin = session.user.isAdmin === true;
        // @ts-ignore
        const userId = session.user.id;

        // On affiche les soirées où je suis participant OU créateur (si jamais je me suis retiré des participants)
        const parties = await prisma.party.findMany({
            where: {
                OR: [
                    { participants: { some: { id: userId } } },
                    { creatorId: userId }
                ]
            },
            include: {
                proposals: {
                    include: {
                        user: { select: { name: true, username: true } },
                        vetos: true,
                    },
                },
                creator: { select: { username: true } },
                participants: { select: { username: true, name: true } },
                vetos: { where: { userId } },
                rankings: true,
            },
            orderBy: { startDate: "desc" },
        });

        const formattedParties = parties.map((party) => {
            const userProposals = party.proposals.filter((p) => p.userId === userId);
            const userVetoCount = party.vetos.length;

            // Calcul Vainqueur (si CLOSED)
            let winners: any[] = [];
            if (party.status === "CLOSED") {
                const validMovies = party.proposals.filter((m) => m.vetos.length === 0);
                const N = validMovies.length;
                const scores: Record<string, number> = {};
                validMovies.forEach((m) => (scores[m.id] = 0));

                party.rankings.forEach((vote) => {
                    if (scores[vote.movieId] !== undefined) {
                        scores[vote.movieId] += N - (vote.rank - 1);
                    }
                });

                const maxScore = Math.max(...Object.values(scores), 0);
                if (maxScore > 0) {
                    winners = validMovies
                        .filter((m) => scores[m.id] === maxScore)
                        .map((m) => ({
                            title: m.title,
                            posterPath: m.posterPath,
                            score: maxScore,
                        }));
                }
            }

            return {
                id: party.id,
                name: party.name,
                status: party.status,
                date: party.startDate,
                creator: party.creator?.username || "Inconnu",
                creatorId: party.creatorId,
                participants: party.participants.map((p) => p.username),
                maxProposals: party.maxProposals,
                maxVetos: party.maxVetos,
                userProposalCount: userProposals.length,
                userVetoCount,
                hasUserVetoed: userVetoCount > 0,
                winners,
                movies: party.proposals.map((prop) => {
                    let isVetoed = false;
                    if (party.status === "VETOING") isVetoed = prop.vetos.some((v) => v.userId === userId);
                    else if (party.status !== "OPEN") isVetoed = prop.vetos.length > 0;

                    return {
                        id: prop.id,
                        title: prop.title,
                        posterPath: prop.posterPath,
                        submittedBy: prop.user.name || prop.user.username,
                        submittedById: prop.userId,
                        isVetoed,
                        tmdbId: prop.tmdbId,
                    };
                }),
            };
        });

        return NextResponse.json({ parties: formattedParties });
    } catch (error) {
        console.error(error);
        return NextResponse.json({ error: "Erreur serveur" }, { status: 500 });
    }
}