// The site's theme, light or dark: the one the visitor chose in the menu of
// the pages (SiteNav.astro), kept in this browser, or else the system's.
// The choice is written as `data-theme` on the root, which the colours of
// global.css follow; without it, they follow the system.

export type Theme = "light" | "dark";
export type ThemeChoice = Theme | "auto";

// Where the choice is kept. The script at the top of each page
// (Base.astro) reads it under the same name before the page is drawn.
const storageKey = "theme";

const darkScheme = "(prefers-color-scheme: dark)";

function isTheme(value: unknown): value is Theme {
  return value === "light" || value === "dark";
}

// The visitor's choice: a theme, or `auto` to follow the system.
export function themeChoice(): ThemeChoice {
  const chosen = document.documentElement.dataset.theme;
  return isTheme(chosen) ? chosen : "auto";
}

// The theme the page is drawn in.
export function currentTheme(): Theme {
  const chosen = themeChoice();
  if (chosen !== "auto") {
    return chosen;
  }
  return window.matchMedia(darkScheme).matches ? "dark" : "light";
}

// Applies and keeps the visitor's choice. A browser that keeps nothing,
// such as in some private windows, still applies it to this page.
export function chooseTheme(choice: ThemeChoice): void {
  const root = document.documentElement;
  if (choice === "auto") {
    delete root.dataset.theme;
  } else {
    root.dataset.theme = choice;
  }
  try {
    if (choice === "auto") {
      localStorage.removeItem(storageKey);
    } else {
      localStorage.setItem(storageKey, choice);
    }
  } catch {
    // Storage refused: the choice lasts as long as the page.
  }
}

// Calls `listener` each time the theme the page is drawn in changes: the
// visitor chose another, or the system turned dark at night. The function
// it returns stops it.
export function onThemeChange(listener: (theme: Theme) => void): () => void {
  let last = currentTheme();
  const changed = () => {
    const next = currentTheme();
    if (next !== last) {
      last = next;
      listener(next);
    }
  };
  const query = window.matchMedia(darkScheme);
  query.addEventListener("change", changed);
  const observer = new MutationObserver(changed);
  observer.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ["data-theme"],
  });
  return () => {
    query.removeEventListener("change", changed);
    observer.disconnect();
  };
}
