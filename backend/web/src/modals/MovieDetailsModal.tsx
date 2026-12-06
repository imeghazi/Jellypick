import { useEffect, useState } from "react";
import { Clock, CalendarDays } from "lucide-react";

import { Modal } from "../components/Modal";
import { MoviePoster } from "../components/MoviePoster";
import { Loading } from "../components/States";
import { api } from "../api/endpoints";
import { useT } from "../i18n";
import type { MovieDetails, SearchMovie } from "../api/types";

/** The props the sheet accepts. */
export interface MovieDetailsModalProps {
  /** The movie whose metadata is shown, used as a placeholder while loading. */
  movie: SearchMovie;
  /** Closes the sheet. */
  onClose: () => void;
}

/** The sheet that shows the full metadata of one movie. */
export function MovieDetailsModal({ movie, onClose }: MovieDetailsModalProps) {
  const t = useT();
  const [details, setDetails] = useState<MovieDetails | null>(null);

  useEffect(() => {
    api
      .movieDetails(movie.tmdb_id)
      .then(setDetails)
      .catch(() => setDetails(null));
  }, [movie.tmdb_id]);

  const title = details?.title ?? movie.title;
  const posterURL = details?.poster_url ?? movie.poster_url;
  const overview = details?.overview ?? movie.overview;
  const releaseDate = details?.release_date ?? movie.release_date;
  const runtime = details?.runtime;

  return (
    <Modal title={title} onClose={onClose} width="lg">
      <div className="grid gap-6 sm:grid-cols-[180px_1fr]">
        <MoviePoster posterURL={posterURL} title={title} height="h-72" />
        <div className="flex flex-col gap-4">
          {releaseDate ? (
            <p className="inline-flex items-center gap-2 text-sm text-slate-500">
              <CalendarDays className="h-4 w-4" />
              {t("search.releaseDate", { date: releaseDate })}
            </p>
          ) : null}
          {runtime ? (
            <p className="inline-flex items-center gap-2 text-sm text-slate-500">
              <Clock className="h-4 w-4" />
              {t("search.runtime", { minutes: runtime })}
            </p>
          ) : null}
          {overview ? (
            <div>
              <h3 className="text-xs font-bold uppercase tracking-wider text-slate-500">
                {t("search.overview")}
              </h3>
              <p className="mt-2 text-sm leading-relaxed text-slate-700 dark:text-slate-300">
                {overview}
              </p>
            </div>
          ) : null}
          {!details ? <Loading /> : null}
        </div>
      </div>
    </Modal>
  );
}