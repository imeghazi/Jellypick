import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const voteSchema = z.object({
    partyId: z.string(),
    movieIds: z.array(z.string()),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        const userId = session?.user?.id;

        if (!userId) return NextResponse.json({ error: "Non connecté" }, { status: 401 });

        const body = await req.json();
        const { partyId, movieIds } = voteSchema.parse(body);

        const party = await prisma.party.findUnique({ where: { id: partyId } });
        if (party?.status !== "VOTING") {
            return NextResponse.json({ error: "Votes fermés" }, { status: 400 });
        }

        await prisma.$transaction(async (tx) => {
            await tx.vote.deleteMany({ where: { userId, partyId } });

            for (let i = 0; i < movieIds.length; i++) {
                await tx.vote.create({
                    data: {
                        userId,
                        partyId,
                        movieId: movieIds[i],
                        rank: i + 1,
                    },
                });
            }
        });

        return NextResponse.json({ success: true });
    } catch (error) {
        return NextResponse.json({ error: "Erreur vote" }, { status: 500 });
    }
}