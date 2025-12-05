import { NextResponse } from "next/server";

export async function GET(
    request: Request,
    { params }: { params: Promise<{ id: string }> }
) {
    // 1. Await des params (Crucial Next.js 15)
    const { id } = await params;
    const apiKey = process.env.TMDB_API_KEY;

    if (!apiKey)
        return NextResponse.json({ error: "Missing API Key" }, { status: 500 });

    try {
        const res = await fetch(
            `https://api.themoviedb.org/3/movie/${id}?api_key=${apiKey}&language=fr-FR&append_to_response=credits`
        );

        if (!res.ok) {
            console.error(`TMDB Error: ${res.status}`);
            return NextResponse.json(
                { error: "TMDB Error" },
                { status: res.status }
            );
        }

        const data = await res.json();

        const director =
            data.credits?.crew?.find((p: any) => p.job === "Director")?.name ||
            "Inconnu";
        const actors =
            data.credits?.cast
                ?.slice(0, 5)
                .map((a: any) => a.name)
                .join(", ") || "Inconnu";
        const genres = data.genres?.map((g: any) => g.name).join(" • ") || "";

        return NextResponse.json({
            director,
            actors,
            genres,
            runtime: data.runtime,
            overview: data.overview,
        });
    } catch (error) {
        console.error(error);
        return NextResponse.json({ error: "Internal Error" }, { status: 500 });
    }
}
