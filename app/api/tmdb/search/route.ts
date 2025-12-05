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

        // 1. On lance les deux recherches en parallèle pour la rapidité
        const [movieRes, personRes] = await Promise.all([
            // Recherche par titre de film
            fetch(
                `https://api.themoviedb.org/3/search/movie?api_key=${apiKey}&query=${encodedQuery}&language=fr-FR&page=1&include_adult=false`
            ),
            // Recherche par nom de personne (Acteur/Réalisateur)
            fetch(
                `https://api.themoviedb.org/3/search/person?api_key=${apiKey}&query=${encodedQuery}&language=fr-FR&page=1&include_adult=false`
            ),
        ]);

        const movieData = await movieRes.json();
        const personData = await personRes.json();

        // 2. Récupération des résultats directs (Films par titre)
        let allMovies = movieData.results || [];

        // 3. Récupération des films via les personnes (Si on tape "Nolan" ou "DiCaprio")
        if (personData.results && personData.results.length > 0) {
            const personMovies = personData.results.flatMap((person: any) => {
                // On ne garde que les films (pas les séries TV) présents dans "known_for"
                return (person.known_for || []).filter(
                    (media: any) => media.media_type === "movie"
                );
            });

            // On ajoute ces films à la liste
            allMovies = [...allMovies, ...personMovies];
        }

        // 4. Dédoublonnage (Un film peut être trouvé par titre ET par acteur)
        const uniqueMoviesMap = new Map();

        allMovies.forEach((movie: any) => {
            // On s'assure d'avoir les champs nécessaires pour le frontend
            if (movie.id && movie.title) {
                // Si doublon, on garde le premier trouvé (souvent le plus pertinent)
                if (!uniqueMoviesMap.has(movie.id)) {
                    uniqueMoviesMap.set(movie.id, movie);
                }
            }
        });

        // Convertir la Map en tableau
        const uniqueResults = Array.from(uniqueMoviesMap.values());

        // (Optionnel) On peut trier par popularité pour que les gros films remontent
        // uniqueResults.sort((a, b) => b.popularity - a.popularity);

        return NextResponse.json({ results: uniqueResults });
    } catch (error) {
        console.error("Erreur TMDB Search:", error);
        return NextResponse.json({ error: "Erreur TMDB" }, { status: 500 });
    }
}
