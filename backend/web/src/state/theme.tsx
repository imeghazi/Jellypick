import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";

/** The theme choices offered in the settings. */
export type Theme = "light" | "dark" | "system";

/** The themes offered in the settings, in display order. */
export const themes: { value: Theme; labelKey: "settings.themeLight" | "settings.themeDark" | "settings.themeSystem" }[] = [
  { value: "light", labelKey: "settings.themeLight" },
  { value: "dark", labelKey: "settings.themeDark" },
  { value: "system", labelKey: "settings.themeSystem" },
];

/** The storage key the chosen theme is remembered under. */
const storageKey = "jellypick.theme";

/** The shape the theme context exposes. */
interface ThemeContextValue {
  /** The theme currently selected. */
  theme: Theme;
  /** Switches the theme and remembers the choice. */
  setTheme: (theme: Theme) => void;
  /** The theme actually painted, resolving "system" against the OS. */
  resolved: "light" | "dark";
}

/** The context holding the theme and its resolver. */
const ThemeContext = createContext<ThemeContextValue | null>(null);

/** The media query the system preference is read from. */
const systemQuery = "(prefers-color-scheme: dark)";

/** Reads the stored theme, falling back to following the system. */
function initialTheme(): Theme {
  try {
    const stored = localStorage.getItem(storageKey);
    if (stored === "light" || stored === "dark" || stored === "system") {
      return stored;
    }
  } catch {
    // A blocked storage simply means the choice is not remembered.
  }
  return "system";
}

/** Remembers the chosen theme, ignoring a blocked storage. */
function persistTheme(theme: Theme): void {
  try {
    localStorage.setItem(storageKey, theme);
  } catch {
    // The interface still switches, the choice is just not remembered.
  }
}

/** Applies or removes the class the stylesheet paints the dark palette with. */
function applyTheme(resolved: "light" | "dark"): void {
  document.documentElement.classList.toggle("dark", resolved === "dark");
}

/** Provides the theme to the whole tree. */
export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(initialTheme);
  const [systemDark, setSystemDark] = useState<boolean>(() =>
    typeof window !== "undefined"
      ? window.matchMedia(systemQuery).matches
      : false,
  );

  useEffect(() => {
    const query = window.matchMedia(systemQuery);
    const onChange = (event: MediaQueryListEvent) => setSystemDark(event.matches);
    query.addEventListener("change", onChange);
    return () => query.removeEventListener("change", onChange);
  }, []);

  const resolved = theme === "system" ? (systemDark ? "dark" : "light") : theme;

  useEffect(() => {
    applyTheme(resolved);
  }, [resolved]);

  const setTheme = useCallback((next: Theme) => {
    persistTheme(next);
    setThemeState(next);
  }, []);

  const value = useMemo<ThemeContextValue>(
    () => ({ theme, setTheme, resolved }),
    [theme, setTheme, resolved],
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

/** Returns the theme and its setter. */
export function useTheme(): ThemeContextValue {
  const context = useContext(ThemeContext);
  if (context === null) {
    throw new Error("useTheme must be used inside a ThemeProvider");
  }
  return context;
}