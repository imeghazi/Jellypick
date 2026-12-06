import { useState } from "react";
import { Link, NavLink, useNavigate } from "react-router";
import { LogOut, Menu, Settings, Shield, Search, PartyPopper, X } from "lucide-react";

import { errorKey, useI18n } from "../i18n";
import { useSession } from "../state/session";
import { ApiError } from "../api/client";
import { useNotify } from "../state/notify";

/** The classes a navigation link paints with in each state. */
const linkClasses =
  "inline-flex items-center gap-2 rounded-xl px-3 py-2 text-sm font-semibold transition " +
  "text-slate-600 hover:bg-surface hover:text-foreground " +
  "dark:text-slate-300 dark:hover:bg-slate-800 dark:hover:text-white";

const activeLinkClasses =
  "bg-primary/10 text-primary dark:bg-primary/20 dark:text-primary";

/** The top bar, holding the navigation and the account menu. */
export function Navbar() {
  const { t } = useI18n();
  const { session, signOut } = useSession();
  const { notify } = useNotify();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);

  const close = () => setOpen(false);

  const handleSignOut = async () => {
    close();
    try {
      await signOut();
      notify(t("auth.signedOut"), "info");
      navigate("/", { replace: true });
    } catch (error) {
      notify(
        error instanceof ApiError
            ? t(errorKey(error.code))
            : t("errors.unknown"),
        "error",
      );
    }
  };

  const links = (
    <>
      <NavLink
        to="/dashboard"
        onClick={close}
        className={({ isActive }) =>
          `${linkClasses} ${isActive ? activeLinkClasses : ""}`
        }
      >
        <PartyPopper className="h-4 w-4" />
        {t("nav.dashboard")}
      </NavLink>
      <NavLink
        to="/search"
        onClick={close}
        className={({ isActive }) =>
          `${linkClasses} ${isActive ? activeLinkClasses : ""}`
        }
      >
        <Search className="h-4 w-4" />
        {t("nav.search")}
      </NavLink>
      {session?.is_admin ? (
        <NavLink
          to="/admin"
          onClick={close}
          className={({ isActive }) =>
            `${linkClasses} ${isActive ? activeLinkClasses : ""}`
          }
        >
          <Shield className="h-4 w-4" />
          {t("nav.admin")}
        </NavLink>
      ) : null}
    </>
  );

  return (
    <header className="sticky top-0 z-40 border-b border-card-border glass-effect">
      <div className="mx-auto flex h-16 max-w-6xl items-center gap-4 px-4">
        <Link to="/" className="flex items-center gap-2 text-xl font-black gradient-text">
          Jellypick
        </Link>

        <nav className="ml-4 hidden items-center gap-1 md:flex">{links}</nav>

        <div className="ml-auto flex items-center gap-2">
          {session ? (
            <>
              <Link
                to="/settings"
                onClick={close}
                aria-label={t("nav.settings")}
                className="rounded-xl p-2 text-slate-500 transition hover:bg-surface hover:text-foreground"
              >
                <Settings className="h-5 w-5" />
              </Link>
              <span className="hidden text-sm font-semibold sm:inline">
                {session.display_name}
              </span>
              <button
                type="button"
                onClick={handleSignOut}
                aria-label={t("nav.signOut")}
                className="rounded-xl p-2 text-slate-500 transition hover:bg-surface hover:text-foreground"
              >
                <LogOut className="h-5 w-5" />
              </button>
            </>
          ) : (
            <Link
              to="/login"
              className="inline-flex h-10 items-center rounded-xl bg-primary px-4 text-sm font-semibold text-white shadow-md transition hover:bg-primary-hover"
            >
              {t("nav.signIn")}
            </Link>
          )}

          <button
            type="button"
            onClick={() => setOpen((current) => !current)}
            aria-label={t("nav.menu")}
            aria-expanded={open}
            className="rounded-xl p-2 text-slate-500 transition hover:bg-surface md:hidden"
          >
            {open ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
          </button>
        </div>
      </div>

      {open ? (
        <nav className="flex flex-col gap-1 border-t border-card-border px-4 py-3 md:hidden">
          {links}
        </nav>
      ) : null}
    </header>
  );
}