import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const deleteSchema = z.object({
    movieId: z.string(),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);
        // @ts-ignore
        if (!session?.user?.id) return NextResponse.json({ error: "Non autorisé" }, { status: 401 });

        const body = await req.json();
        const { movieId } = deleteSchema.parse(body);

        const movie = await prisma.movieProposal.findUnique({
            where: { id: movieId },
            include: { party: true },
        });

        if (!movie) return NextResponse.json({ error: "Film introuvable" }, { status: 404 });

        // @ts-ignore
        const isOwner = movie.userId === session.user.id;
        // @ts-ignore
        const isAdmin = session.user.isAdmin === true;

        if (!isOwner && !isAdmin) {
            return NextResponse.json({ error: "Interdit" }, { status: 403 });
        }

        if (movie.party.status !== "OPEN") {
            return NextResponse.json({ error: "Session verrouillée" }, { status: 400 });
        }

        await prisma.movieProposal.delete({ where: { id: movieId } });

        return NextResponse.json({ success: true });
    } catch (error) {
        return NextResponse.json({ error: "Erreur serveur" }, { status: 500 });
    }
}