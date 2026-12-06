import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Search as SearchIcon } from "lucide-react";

import { Button } from "../components/Button";
import { Input } from "../components/Input";
import { MoviePoster } from "../components/MoviePoster";
import { EmptyState, ErrorState } from "../components/States";
import { MovieDetailsModal } from "../modals/MovieDetailsModal";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import type { Party, SearchMovie } from "../api/types";

/** How long to wait after the last keystroke before querying the catalogue. */
const debounceFor = 350;

/** The catalogue search page, where a movie is proposed to a party. */
export function Search() {
  const t = useT();
  const { notify } = useNotify();

  const [query, setQuery] = useState("");
  const [results, setResults] = useState<SearchMovie[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [parties, setParties] = useState<Party[]>([]);
  const [partyID, setPartyID] = useState<number | null>(null);
  const [proposing, setProposing] = useState<number | null>(null);
  const [details, setDetails] = useState<SearchMovie | null>(null);
  const timer = useRef<number | null>(null);

  useEffect(() => {
    api
      .listParties()
      .then((list) => {
        setParties(list);
        setPartyID((current) => current ?? list[0]?.id ?? null);
      })
      .catch(() => setParties([]));
  }, []);

  const runSearch = useCallback(
    async (term: string) => {
      if (term.trim().length === 0) {
        setResults(null);
        setError(null);
        return;
      }

      setError(null);
      try {
        setResults(await api.searchMovies(term.trim()));
      } catch (caught) {
        setResults(null);
        setError(
          caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
        );
      }
    },
    [t],
  );

  useEffect(() => {
    if (timer.current !== null) {
      window.clearTimeout(timer.current);
    }
    timer.current = window.setTimeout(() => void runSearch(query), debounceFor);
    return () => {
      if (timer.current !== null) {
        window.clearTimeout(timer.current);
      }
    };
  }, [query, runSearch]);

  const handlePropose = async (movie: SearchMovie) => {
    if (partyID === null) {
      notify(t("search.pickParty"), "error");
      return;
    }

    setProposing(movie.tmdb_id);
    try {
      await api.propose(partyID, movie.tmdb_id);
      notify(t("search.proposeDone", { title: movie.title }), "success");
    } catch (caught) {
      notify(
        caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
        "error",
      );
    } finally {
      setProposing(null);
    }
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    void runSearch(query);
  };

  return (
    <div className="mx-auto max-w-5xl px-4 py-10">
      <h1 className="text-3xl font-black">{t("search.title")}</h1>

      <form onSubmit={handleSubmit} className="mt-6 flex flex-col gap-4 sm:flex-row sm:items-end">
        <div className="flex-1">
          <Input
            icon={<SearchIcon className="h-4 w-4" />}
            placeholder={t("search.placeholder")}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            aria-label={t("search.title")}
          />
        </div>
        {parties.length > 0 ? (
          <label className="flex flex-col gap-2 text-xs font-bold uppercase tracking-wider text-slate-500">
            {t("search.pickParty")}
            <select
              value={partyID ?? ""}
              onChange={(event) => setPartyID(Number(event.target.value))}
              className="h-11 rounded-lg border border-card-border bg-card px-3 text-sm text-foreground"
            >
              {parties.map((party) => (
                <option key={party.id} value={party.id}>
                  {party.name}
                </option>
              ))}
            </select>
          </label>
        ) : null}
      </form>

      <div className="mt-8">
        {error ? (
          <ErrorState message={error} retry={() => void runSearch(query)} />
        ) : results === null ? (
          <EmptyState>{t("search.empty")}</EmptyState>
        ) : results.length === 0 ? (
          <EmptyState>{t("search.noResults", { query })}</EmptyState>
        ) : (
          <ul className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4">
            {results.map((movie) => (
              <li
                key={movie.tmdb_id}
                className="flex flex-col rounded-2xl border border-card-border bg-card p-3 shadow-sm"
              >
                <button
                  type="button"
                  onClick={() => setDetails(movie)}
                  className="text-left"
                  aria-label={t("search.details")}
                >
                  <MoviePoster posterURL={movie.poster_url} title={movie.title} height="h-72" />
                </button>
                <h2 className="mt-3 line-clamp-2 text-sm font-bold">{movie.title}</h2>
                {movie.release_date ? (
                  <p className="mt-1 text-xs text-slate-500">
                    {t("search.releaseDate", { date: movie.release_date })}
                  </p>
                ) : null}
                <div className="mt-3 flex gap-2">
                  <Button
                    size="sm"
                    full
                    busy={proposing === movie.tmdb_id}
                    onClick={() => void handlePropose(movie)}
                  >
                    {t("search.propose")}
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>

      {details ? (
        <MovieDetailsModal movie={details} onClose={() => setDetails(null)} />
      ) : null}
    </div>
  );
}