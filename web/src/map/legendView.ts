import { formatList, formatShortDate, type Locale } from "../i18n/locales";
import { en, type MessageKey } from "../i18n/messages/en";
import { translator } from "../i18n/translate";
import {
  cellZoom,
  ignoresStationFilters,
  isApproximate,
  tileMinZoom,
} from "./cellLayers";
import { filesText, type OperatorFile } from "./cells";
import type { Filters } from "./filters";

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
  // What the legend says when folded, in one short line: each file with its
  // date, such as "Swisscom 12 Oct 2026 · Sunrise 2 Sept 2026"; the
  // operators without one, "no Salt"; and why cells are not shown, if so.
  summary: {
    files: string | undefined;
    missing: string | undefined;
    error: string | undefined;
  };
  // A line in place of the rest: loading, or the cells cannot be loaded.
  status: { text: string; error: boolean } | undefined;
  // Which marks the map draws at this zoom: none below the tiles' zooms, a
  // point per place below zoom 12, a sector per direction from it.
  scale: "none" | "positions" | "directions";
  // What zooming in would show.
  hint: string | undefined;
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
    zoom < tileMinZoom ? "none" : zoom < cellZoom ? "positions" : "directions";
  const view: LegendView = {
    summary: { files: undefined, missing: undefined, error: undefined },
    status: undefined,
    scale,
    hint: undefined,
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
    view.summary.error = text;
    return view;
  }
  const { loaded, missing } = filesText(locale, files.latest);
  view.loaded =
    loaded === undefined
      ? undefined
      : t("cells.filesLoaded", { files: loaded });
  const short = shortFiles(locale, files.latest);
  view.summary.files = short.files;
  if (missing !== undefined) {
    view.missing = t("mapCells.missing", { operators: missing });
    view.summary.missing = short.missing;
  }
  if (tilesFailed) {
    const text = t("mapCells.error");
    view.status = { text, error: true };
    // Folded, the legend still names the missing files.
    view.summary.error = text;
  }
  if (scale === "none") {
    view.hint = t("mapCells.zoomIn");
  } else if (scale === "positions") {
    view.hint = t("mapCells.zoomForDirections");
  }
  const approximate: string[] = [];
  if (isApproximate(filters, zoom)) {
    approximate.push(t("mapCells.approximate"));
  }
  if (ignoresStationFilters(filters, zoom)) {
    approximate.push(t("mapCells.stationFilters"));
  }
  if (approximate.length > 0) {
    view.approximate = approximate.join(" ");
  }
  return view;
}

// The files in few words, for the folded legend: "Swisscom 12 Oct 2026 ·
// Sunrise 2 Sep 2026", and "Salt: none".
function shortFiles(
  locale: Locale,
  latest: OperatorFile[],
): { files: string | undefined; missing: string | undefined } {
  const t = translator(locale);
  const name = (operator: string) => {
    const key = `operator.${operator}`;
    return Object.hasOwn(en, key) ? t(key as MessageKey) : operator;
  };
  const files: string[] = [];
  const missing: string[] = [];
  for (const { operator, file } of latest) {
    if (file == null) {
      missing.push(name(operator));
    } else {
      files.push(
        t("mapCells.summaryFile", {
          operator: name(operator),
          date: formatShortDate(locale, new Date(file.state)),
        }),
      );
    }
  }
  return {
    files: files.length === 0 ? undefined : files.join(" · "),
    missing:
      missing.length === 0
        ? undefined
        : t("mapCells.summaryMissing", {
            operators: formatList(locale, missing),
          }),
  };
}
