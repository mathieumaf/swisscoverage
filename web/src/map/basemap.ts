import {
  type LayerSpecification,
  type Map as MapLibreMap,
  type StyleSpecification,
  setWorkerUrl,
} from "maplibre-gl";
import workerUrl from "maplibre-gl/dist/maplibre-gl-worker.mjs?url";
import { browserTimeoutMs } from "../api/client";
import type { Locale } from "../i18n/locales";
import type { Theme } from "../theme";
import {
  baseMapStyles,
  carryOver,
  fallbackStyle,
  localizeBaseMap,
  retouchDark,
} from "./baseMapStyle";

// What the map of every station, the map of what changed and the map at the
// head of a station's page share: MapLibre's worker, the base map in the site's theme and what
// replaces it when it fails.

// MapLibre draws in a worker, served from this site. Its default address is
// relative to the library, which the bundler moves.
setWorkerUrl(workerUrl);

// Switzerland, with a margin for the stations near the border, and how far
// a map may be moved.
type Extent = [[number, number], [number, number]];
export const switzerland: Extent = [
  [5.8, 45.75],
  [10.6, 47.85],
];
export const mapLimits: Extent = [
  [3.5, 44.5],
  [13, 49],
];

// The base map's style, read here rather than by MapLibre, which would never
// finish loading without it: when it fails, the map is drawn on a plain
// background, and `failed` says so.
export async function loadBaseMap(
  theme: Theme,
  locale: Locale,
): Promise<{
  style: StyleSpecification;
  failed: boolean;
}> {
  try {
    const response = await fetch(baseMapStyles[theme], {
      signal: AbortSignal.timeout(browserTimeoutMs),
    });
    if (!response.ok) {
      throw new Error(`The base map answered ${response.status}`);
    }
    const style = (await response.json()) as StyleSpecification;
    return {
      style: localizeBaseMap(
        theme === "dark" ? retouchDark(style) : style,
        locale,
      ),
      failed: false,
    };
  } catch (cause) {
    console.error("Loading the base map failed:", cause);
    return { style: fallbackStyle(theme), failed: true };
  }
}

// The theme each map was last asked to switch to: of two switches in quick
// succession, only the last one is drawn, whichever style arrives first,
// and none once the map is removed.
const requested = new WeakMap<MapLibreMap, Theme>();

// Puts the base map of another theme under what the site draws on it: the
// site's sources and layers stay, as do its images, and only the base map's
// layers change (MapLibre compares the two styles). `restyle` gives the
// site's layers their colours in that theme. When the style cannot be
// loaded, the map stays as it is. Says whether it changed the style.
export async function switchBaseMap(
  map: MapLibreMap,
  theme: Theme,
  locale: Locale,
  restyle: (layer: LayerSpecification) => LayerSpecification = (layer) => layer,
): Promise<boolean> {
  if (!requested.has(map)) {
    map.once("remove", () => requested.delete(map));
  }
  requested.set(map, theme);
  const { style, failed } = await loadBaseMap(theme, locale);
  if (failed || requested.get(map) !== theme) {
    return false;
  }
  map.setStyle(style, {
    transformStyle: (previous, next) =>
      previous ? carryOver(previous, next, restyle) : next,
  });
  return true;
}
