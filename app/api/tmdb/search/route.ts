import { NextResponse } from "next/server";

export async function GET(request: Request) {
    const { searchParams } = new URL(request.url);
    const query = searchParams.get("query");

    if (!query) {
        return NextResponse.json({ results: [] });
    }

    const apiKey = process.env.TMDB_API_KEY;
    if (!apiKey) {
        return NextResponse.json(
            { error: "API Key manquante" },
            { status: 500 }
        );
    }

    try {
        const encodedQuery = encodeURIComponent(query);

        const [movieRes, personRes] = await Promise.all([
            fetch(
                `https://api.themoviedb.org/3/search/movie?api_key=${apiKey}&query=${encodedQuery}&language=fr-FR&page=1&include_adult=false`
            ),
            fetch(
                `https://api.themoviedb.org/3/search/person?api_key=${apiKey}&query=${encodedQuery}&language=fr-FR&page=1&include_adult=false`
            ),
        ]);

        const movieData = await movieRes.json();
        const personData = await personRes.json();

        let allMovies = movieData.results || [];

        if (personData.results && personData.results.length > 0) {
            const personMovies = personData.results.flatMap((person: any) => {
                return (person.known_for || []).filter(
                    (media: any) => media.media_type === "movie"
                );
            });

            allMovies = [...allMovies, ...personMovies];
        }

        const uniqueMoviesMap = new Map();

        allMovies.forEach((movie: any) => {
            if (movie.id && movie.title) {
                if (!uniqueMoviesMap.has(movie.id)) {
                    uniqueMoviesMap.set(movie.id, movie);
                }
            }
        });

        const uniqueResults = Array.from(uniqueMoviesMap.values());

        uniqueResults.sort((a, b) => b.popularity - a.popularity);

        return NextResponse.json({ results: uniqueResults });
    } catch (error) {
        console.error("Erreur TMDB Search:", error);
        return NextResponse.json({ error: "Erreur TMDB" }, { status: 500 });
    }
}
