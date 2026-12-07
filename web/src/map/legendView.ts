import type { Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import {
  bandColors,
  cellZoom,
  isApproximate,
  noBandColor,
  tileMinZoom,
} from "./cellLayers";
import { filesText, type OperatorFile } from "./cells";
import { bands, type Filters } from "./filters";

// What the legend of the cells on the map says, from the answer of
// GET /v1/cells/files, the zoom and the filters. The rule for the cells
// (docs/roadmap.md): wherever the map shows cells, it says which operators
// have no file, and the date of each file shown.

export type CellFilesState =
  | { type: "loading" }
  // GET /v1/cells/files failed: the map cannot say whose cells are missing,
  // so it shows none.
  | { type: "error" }
  | { type: "ready"; latest: OperatorFile[] };

export interface LegendView {
  // What the legend says when folded, such as "No file from Salt".
  summary: string | undefined;
  // A line in place of the rest: loading, or the cells cannot be loaded.
  status: { text: string; error: boolean } | undefined;
  // Which marks the map draws at this zoom: none below the tiles' zooms, a
  // point per place below zoom 12, a beam per cell from it.
  scale: "none" | "positions" | "beams";
  // What zooming in would show.
  hint: string | undefined;
  // The bands the filters keep, with their colour, for the beams.
  bands: { label: string; color: string }[];
  // The filters keep some bands and some technologies, and this zoom cannot
  // tell which cell has which.
  approximate: string | undefined;
  // "Antenna files in: Swisscom (as of 12 October 2026) and …".
  loaded: string | undefined;
  // "No antenna file yet from Salt: …".
  missing: string | undefined;
  // Every value is shown: whether the cells are drawn at all.
  drawn: boolean;
}

export function legendView(
  locale: Locale,
  files: CellFilesState,
  tilesFailed: boolean,
  zoom: number,
  filters: Filters,
): LegendView {
  const t = translator(locale);
  const scale =
    zoom < tileMinZoom ? "none" : zoom < cellZoom ? "positions" : "beams";
  const view: LegendView = {
    summary: undefined,
    status: undefined,
    scale,
    hint: undefined,
    bands: [],
    approximate: undefined,
    loaded: undefined,
    missing: undefined,
    drawn: files.type === "ready",
  };
  if (files.type === "loading") {
    view.status = { text: t("mapCells.loading"), error: false };
    return view;
  }
  if (files.type === "error") {
    const text = t("mapCells.error");
    view.status = { text, error: true };
    view.summary = text;
    return view;
  }
  const { loaded, missing } = filesText(locale, files.latest);
  view.loaded =
    loaded === undefined
      ? undefined
      : t("cells.filesLoaded", { files: loaded });
  if (missing !== undefined) {
    view.missing = t("mapCells.missing", { operators: missing });
    view.summary = t("mapCells.missingShort", { operators: missing });
  }
  if (tilesFailed) {
    const text = t("mapCells.error");
    view.status = { text, error: true };
    // Folded, the legend still names the missing files.
    view.summary =
      view.summary === undefined ? text : `${text} ${view.summary}`;
  }
  if (scale === "none") {
    view.hint = t("mapCells.zoomIn");
  } else if (scale === "positions") {
    view.hint = t("mapCells.zoomForBeams");
  } else {
    view.bands = bands
      .filter((band) => filters.bands.has(band))
      .map((band) => ({ label: `${band} MHz`, color: bandColors[band] }));
    if (filters.bands.size === bands.length) {
      view.bands.push({ label: t("mapCells.noBand"), color: noBandColor });
    }
  }
  if (isApproximate(filters, zoom)) {
    view.approximate = t("mapCells.approximate");
  }
  return view;
}
