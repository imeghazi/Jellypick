import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";

export async function GET(
    req: Request,
    { params }: { params: Promise<{ id: string }> }
) {
    const { id } = await params;
    const session = await getServerSession(authOptions);

    // @ts-ignore
    if (!session?.user?.id) return NextResponse.json({ error: "Non connecté" }, { status: 401 });

    try {
        const votes = await prisma.vote.findMany({
            where: {
                partyId: id,
                // @ts-ignore
                userId: session.user.id,
            },
            orderBy: { rank: "asc" },
            select: { movieId: true },
        });

        return NextResponse.json(votes.map((v) => v.movieId));
    } catch (error) {
        return NextResponse.json({ error: "Erreur serveur" }, { status: 500 });
    }
}