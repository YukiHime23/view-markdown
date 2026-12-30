import type { ThemePreference } from "./types.ts";

export const THEME_STORAGE_KEY = "mdui.theme";

export function loadThemePreference(): ThemePreference {
  try {
    const raw = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (raw === "light" || raw === "dark" || raw === "system") {
      return raw;
    }
  } catch {
    // Ignore storage access errors in restricted webviews.
  }
  return "light";
}

export function saveThemePreference(pref: ThemePreference): void {
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, pref);
  } catch {
    // Ignore storage access errors.
  }
}

export function resolveEffectiveTheme(pref: ThemePreference): "light" | "dark" {
  if (pref === "dark") return "dark";
  if (pref === "light") return "light";
  if (typeof window !== "undefined" && typeof window.matchMedia === "function") {
    return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }
  return "light";
}

export function applyThemeToDocument(pref: ThemePreference): "light" | "dark" {
  const effective = resolveEffectiveTheme(pref);
  if (typeof document !== "undefined") {
    document.documentElement.setAttribute("data-theme", effective);
  }
  return effective;
}
