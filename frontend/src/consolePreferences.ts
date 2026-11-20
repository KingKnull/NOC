import { setOperationalTimezoneMode, type TimezoneMode } from "./operationalFormatting";

export type ThemeMode = "dark" | "light";
export type DirectionMode = "ltr" | "rtl";
export type DensityMode = "comfortable" | "compact";

// Browser chrome follows the same resolved CSS palette as the application.
export function themeColor(): string {
  return typeof document === "undefined" ? "" : getComputedStyle(document.documentElement).getPropertyValue("--bg").trim();
}

export const STORAGE_KEYS = {
  theme: "aether-atlas:theme",
  direction: "aether-atlas:direction",
  density: "aether-atlas:density",
  timezone: "aether-atlas:timezone",
} as const;

export function browserSetting(key: string): string | null {
  try {
    return typeof localStorage !== "undefined" ? localStorage.getItem(key) : null;
  } catch {
    return null;
  }
}

export function saveBrowserSetting(key: string, value: string): void {
  try {
    if (typeof localStorage !== "undefined") localStorage.setItem(key, value);
  } catch {
    // Presentation preferences stay active in memory when storage is unavailable.
  }
}

export function readInitialTheme(): ThemeMode {
  const stored = browserSetting(STORAGE_KEYS.theme);
  if (stored === "light" || stored === "dark") return stored;
  try {
    if (typeof window !== "undefined" && window.matchMedia?.("(prefers-color-scheme: light)").matches) {
      return "light";
    }
  } catch {
    // Default to operational dark palette when media queries are unavailable.
  }
  return "dark";
}

export function readInitialDirection(): DirectionMode {
  if (typeof document !== "undefined") {
    const lang = document.documentElement.lang?.toLowerCase().split("-")[0] || "";
    if (lang === "ar") return "rtl";
  }
  return browserSetting(STORAGE_KEYS.direction) === "rtl" ? "rtl" : "ltr";
}

export function readInitialDensity(): DensityMode {
  return browserSetting(STORAGE_KEYS.density) === "compact" ? "compact" : "comfortable";
}

export function readInitialTimezone(): TimezoneMode {
  const mode: TimezoneMode = browserSetting(STORAGE_KEYS.timezone) === "local" ? "local" : "utc";
  setOperationalTimezoneMode(mode);
  return mode;
}

// Synchronizes theme, direction, native color-scheme, and browser chrome color on
// <html> so boot/login screens, native <dialog> backdrops, form popups, and
// scrollbars match the active operational theme without inline CSP violations.
export function syncDocumentPreferences(theme: ThemeMode, direction: DirectionMode): void {
  if (typeof document === "undefined") return;
  const root = document.documentElement;
  root.classList.toggle("theme-light", theme === "light");
  root.classList.toggle("theme-dark", theme === "dark");
  root.style.colorScheme = theme;
  root.dir = direction;
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute("content", themeColor());
  }
}

// Uses User-Agent Client Hints with userAgent fallback instead of deprecated navigator.platform.
export function isAppleModifierPlatform(): boolean {
  if (typeof navigator === "undefined") return false;
  const uaData = (navigator as Navigator & { userAgentData?: { platform?: string } }).userAgentData;
  const source = uaData?.platform || navigator.userAgent || "";
  return /Mac|iPhone|iPad|iPod/i.test(source);
}
