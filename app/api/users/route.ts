import { NextResponse } from "next/server";
import { getServerSession } from "next-auth";
import { authOptions } from "@/app/api/auth/[...nextauth]/route";
import { prisma } from "@/lib/prisma";

export async function GET() {
    const session = await getServerSession(authOptions);
    if (!session) return NextResponse.json({ error: "Non autorisé" }, { status: 401 });

    const users = await prisma.user.findMany({
        // Ajout de canCreateUsers
        select: { id: true, username: true, name: true, isAdmin: true, canCreateUsers: true },
        orderBy: { username: "asc" },
    });

    return NextResponse.json(users);
}