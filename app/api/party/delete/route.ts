import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";
import { z } from "zod";

const deleteSchema = z.object({
    partyId: z.string(),
});

export async function POST(req: Request) {
    try {
        const session = await getServerSession(authOptions);

        // @ts-ignore
        if (!session?.user?.isAdmin) {
            return NextResponse.json({ error: "Accès refusé. Réservé aux admins." }, { status: 403 });
        }

        const body = await req.json();
        const { partyId } = deleteSchema.parse(body);

        await prisma.party.delete({
            where: { id: partyId },
        });

        return NextResponse.json({ success: true });
    } catch (error) {
        console.error("Erreur suppression party:", error);
        return NextResponse.json({ error: "Erreur serveur lors de la suppression" }, { status: 500 });
    }
}