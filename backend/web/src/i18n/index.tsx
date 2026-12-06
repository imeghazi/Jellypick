import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from "react";

import { en, type TranslationKey, type TranslationValues } from "./en";
import { fr } from "./fr";

/** The languages the interface can be rendered in. */
export type Language = "en" | "fr";

/** The languages offered in the settings, in display order. */
export const languages: { value: Language; label: string }[] = [
  { value: "en", label: "English" },
  { value: "fr", label: "Français" },
];

/** The storage key the chosen language is remembered under. */
const storageKey = "jellypick.language";

/** The dictionaries, keyed by language. */
const dictionaries: Record<Language, Record<TranslationKey, string>> = {
  en,
  fr,
};

/** The shape the translation context exposes. */
interface I18nContextValue {
  /** The language currently rendered. */
  language: Language;
  /** Switches the interface language and remembers the choice. */
  setLanguage: (language: Language) => void;
  /** Renders one string, interpolating the given values. */
  t: (key: TranslationKey, values?: TranslationValues) => string;
}

/** The context holding the language and the translation function. */
const I18nContext = createContext<I18nContextValue | null>(null);

/** Reads the stored language, falling back to English. */
function initialLanguage(): Language {
  try {
    const stored = localStorage.getItem(storageKey);
    if (stored === "en" || stored === "fr") {
      return stored;
    }
  } catch {
    // A blocked storage simply means the choice is not remembered.
  }
  return "en";
}

/** Remembers the chosen language, ignoring a blocked storage. */
function persistLanguage(language: Language): void {
  try {
    localStorage.setItem(storageKey, language);
  } catch {
    // The interface still switches, the choice is just not remembered.
  }
}

/** Replaces every {name} placeholder with its value. */
function interpolate(template: string, values: TranslationValues): string {
  return template.replace(/\{(\w+)\}/g, (match, name: string) => {
    const value = values[name];
    return value === undefined ? match : String(value);
  });
}

/** Provides the interface language to the whole tree. */
export function I18nProvider({ children }: { children: ReactNode }) {
  const [language, setLanguageState] = useState<Language>(initialLanguage);

  const setLanguage = useCallback((next: Language) => {
    persistLanguage(next);
    setLanguageState(next);
    document.documentElement.lang = next;
  }, []);

  const t = useCallback(
    (key: TranslationKey, values?: TranslationValues): string => {
      const template = dictionaries[language][key] ?? en[key] ?? key;
      return values ? interpolate(template, values) : template;
    },
    [language],
  );

  const value = useMemo<I18nContextValue>(
    () => ({ language, setLanguage, t }),
    [language, setLanguage, t],
  );

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

/** Returns the translation function and the active language. */
export function useI18n(): I18nContextValue {
  const context = useContext(I18nContext);
  if (context === null) {
    throw new Error("useI18n must be used inside an I18nProvider");
  }
  return context;
}

/** Returns the translation function bound to the active language. */
export function useT(): (key: TranslationKey, values?: TranslationValues) => string {
  return useI18n().t;
}

/** Every translation key that renders a server error code. */
const errorCodes = new Set(
  (Object.keys(en) as TranslationKey[]).filter((key) => key.startsWith("errors.")),
);

/**
 * Maps a server error code onto a translation key.
 *
 * The API codes are untrusted strings, so an unknown code falls back to the
 * generic failure message instead of rendering a bare key.
 *
 * @param code the error code carried by an ApiError.
 * @returns the translation key to render for that code.
 */
export function errorKey(code: string): TranslationKey {
  const key = `errors.${code}` as TranslationKey;
  return errorCodes.has(key) ? key : "errors.unknown";
}