import { Film } from "lucide-react";

/** The props the poster accepts. */
export interface MoviePosterProps {
  /** The absolute poster URL, empty when the movie has none. */
  posterURL?: string;
  /** The title painted as the accessible name. */
  title: string;
  /** The height class to paint. */
  height?: string;
}

/** A poster, or a placeholder when the movie has no artwork. */
export function MoviePoster({ posterURL, title, height = "h-64" }: MoviePosterProps) {
  if (!posterURL) {
    return (
      <div
        className={`flex ${height} w-full items-center justify-center rounded-xl bg-surface text-slate-400`}
        role="img"
        aria-label={title}
      >
        <Film className="h-10 w-10" />
      </div>
    );
  }

  return (
    <img
      src={posterURL}
      alt={title}
      loading="lazy"
      className={`${height} w-full rounded-xl object-cover`}
    />
  );
}