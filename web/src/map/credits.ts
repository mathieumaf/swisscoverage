import type { Locale } from "../i18n/locales";
import { translate } from "../i18n/translate";

// OFCOM's public file. Its terms ask for the author, the title and a link to
// the dataset.
export const ofcomDataset =
  "https://data.geo.admin.ch/browser/index.html#/collections/ch.bakom.standorte-mobilfunkanlagen";

// OFCOM's credit on the map, as HTML, once without the cells and once with
// them. The second holds the first: MapLibre drops a credit that another one
// holds, so the map shows OFCOM once, with the antenna database only while
// the cells are drawn.
export function mapCredits(locale: Locale): {
  stations: string;
  cells: string;
} {
  const office = `<a href="${ofcomDataset}" target="_blank" rel="noopener" title="${translate(locale, "map.attributionTitle")}">${translate(locale, "map.attributionOffice")}</a>`;
  return {
    stations: translate(locale, "map.attribution", { office }),
    cells: translate(locale, "mapCells.attribution", { office }),
  };
}

// Folds a map's credits that MapLibre shows unfolded behind their button, as
// a drag does.
export function foldCredits(container: ParentNode): void {
  container
    .querySelector(".maplibregl-compact-show")
    ?.classList.remove("maplibregl-compact-show");
}

// Folds them five seconds from now, as OpenStreetMap's attribution guidelines
// allow, unless the visitor uses their button first. Returns what cancels it.
export function foldCreditsSoon(container: ParentNode): () => void {
  const timer = window.setTimeout(() => foldCredits(container), 5000);
  const cancel = () => window.clearTimeout(timer);
  container
    .querySelector(".maplibregl-ctrl-attrib-button")
    ?.addEventListener("click", cancel, { once: true });
  return cancel;
}
