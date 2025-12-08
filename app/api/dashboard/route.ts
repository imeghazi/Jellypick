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
        const userId = session.user.id;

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
                creator: { select: { username: true, name: true } },
                participants: { select: { id: true, username: true, name: true } },
                vetos: { where: { userId } },
                rankings: true,
            },
            orderBy: { startDate: "desc" },
        });

        const formattedParties = parties.map((party) => {
            const userProposals = party.proposals.filter((p) => p.userId === userId);
            const userVetoCount = party.vetos.length;
            const totalParticipants = party.participants.length;

            const finishedProposing = party.participants.filter(p =>
                party.proposals.filter(prop => prop.userId === p.id).length >= party.maxProposals
            ).length;

            const allVetos = party.proposals.flatMap(m => m.vetos);
            const finishedVetoing = party.participants.filter(p =>
                allVetos.filter(v => v.userId === p.id).length >= party.maxVetos
            ).length;

            const validMoviesCount = party.proposals.filter(m => m.vetos.length === 0).length;
            const finishedVoting = party.participants.filter(p => {
                const userVoteCount = party.rankings.filter(r => r.userId === p.id).length;
                return validMoviesCount > 0 && userVoteCount >= validMoviesCount;
            }).length;

            let winners: any[] = [];
            if (party.status === "CLOSED" || party.status === "FINISHED") {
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
                creator: party.creator ? {
                    username: party.creator.username,
                    name: party.creator.name
                } : { username: "Inconnu", name: null },
                creatorId: party.creatorId,
                participants: party.participants.map((p) => p.username),

                stats: {
                    totalParticipants,
                    finishedProposing,
                    finishedVetoing,
                    finishedVoting
                },

                maxProposals: party.maxProposals,
                maxVetos: party.maxVetos,
                userProposalCount: userProposals.length,
                userVetoCount,
                hasUserVetoed: userVetoCount > 0,
                winners,
                movies: party.proposals.map((prop) => {
                    let isVetoed = false;
                    // Logique Veto pour le dashboard
                    if (party.status === "VETOING") isVetoed = prop.vetos.some((v) => v.userId === userId);
                    else if (party.status !== "OPEN") isVetoed = prop.vetos.length > 0;

                    return {
                        id: prop.id,
                        title: prop.title,
                        posterPath: prop.posterPath,
                        // CORRECTION ICI : Renvoie un objet UserDisplay
                        submittedBy: {
                            username: prop.user.username,
                            name: prop.user.name
                        },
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