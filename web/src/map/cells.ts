import type { components } from "../api/schema";
import {
  formatDate,
  formatList,
  formatNumber,
  formatShortDate,
  type Locale,
} from "../i18n/locales";
import { en, type MessageKey } from "../i18n/messages/en";
import { translator } from "../i18n/translate";
import type { Operator } from "./stations";

// A station's cells as its page shows them, from GET /v1/stations/{id}/cells
// (decision 47): grouped by technology and band, each with where it points,
// and what the page must say when there are none.

export type StationCellList = components["schemas"]["StationCellList"];
export type StationCell = components["schemas"]["StationCell"];
export type OperatorFile = components["schemas"]["OperatorFile"];
export type CellFile = NonNullable<OperatorFile["file"]>;
type CellSource = StationCell["file"];

// The most cells the page asks for, in one request: the most the API gives
// at once. The most any station had with the files of 4 December 2026 was
// 88, so the page says how many it leaves out rather than asking again.
export const cellLimit = 1000;

// A value of a cell in words, under its label.
export interface CellValue {
  label: MessageKey;
  value: string;
}

// One cell as its line on the page shows it.
export interface CellText {
  // Its file and row, which name it (decision 47).
  key: string;
  // Column C as written, such as "HOSO 8P".
  code: string;
  // Such as "5G", or that it is not stated.
  technology: string;
  // Such as "Band 3600", or that the frequency is in none.
  band: string;
  // Degrees to turn an arrow pointing north, or undefined when not given.
  azimuth: number | undefined;
  direction: string;
  height: string;
  frequency: string;
  commissioned: string;
  // The same day in few characters, such as "7 Oct 2024", when stated.
  since: string | undefined;
  // Metres from the station's position, only when it is not the same.
  distance: string | undefined;
  // The values that differ between the station's cells.
  others: CellValue[];
}

export interface CellGroup {
  // Such as "5G · 3600 MHz".
  title: string;
  cells: CellText[];
}

// Which files are in, for the rule for the cells (docs/roadmap.md): wherever
// cells are shown, the page says whose are missing.
export interface FilesText {
  // "Swisscom, as of 12 October 2026 and Sunrise, as of 2 September 2026".
  loaded: string | undefined;
  // "Salt".
  missing: string | undefined;
}

export type CellsView =
  // The API failed or could not be reached.
  | { type: "error" }
  // The station's operator is not one whose files the project requests.
  | { type: "notRequested"; files: FilesText }
  // The station's operator has no file loaded yet, such as Salt.
  | { type: "noFile"; files: FilesText }
  // The latest public file no longer has the station: cells are linked to
  // today's sites only.
  | { type: "notPublished"; files: FilesText }
  // The operator's file has no cell for this station.
  | { type: "none"; file: CellFile; files: FilesText }
  | {
      type: "cells";
      sources: CellSource[];
      files: FilesText;
      groups: CellGroup[];
      // The values every cell shares, said once.
      common: CellValue[];
      // The labels of the values no cell gives.
      blank: MessageKey[];
      shown: number;
      total: number;
    };

// What the page shows of a station's cells, from the API's answer, or its
// absence when the request failed.
export function cellsView(
  locale: Locale,
  station: { operator: Operator; published: boolean },
  list: StationCellList | undefined,
): CellsView {
  if (list === undefined) {
    return { type: "error" };
  }
  const files = filesText(locale, list.latestFiles);
  if (list.cells.length > 0) {
    return {
      type: "cells",
      sources: sourcesOf(list.cells),
      files,
      ...describeCells(locale, list.cells),
      shown: list.cells.length,
      total: list.total,
    };
  }
  // latestFiles names every operator whose files the project requests.
  const entry = list.latestFiles.find(
    (one) => one.operator === station.operator,
  );
  if (entry === undefined) {
    return { type: "notRequested", files };
  }
  const file = entry.file;
  if (file == null) {
    return { type: "noFile", files };
  }
  if (!station.published) {
    return { type: "notPublished", files };
  }
  return { type: "none", file, files };
}

// A value of the contract in words: its message, or the value as the API
// gives it when the contract has gained one the site does not know yet.
function word(locale: Locale, prefix: string, value: string): string {
  const key = `${prefix}.${value}`;
  return Object.hasOwn(en, key) ? translator(locale)(key as MessageKey) : value;
}

export function filesText(locale: Locale, latest: OperatorFile[]): FilesText {
  const t = translator(locale);
  const loaded: string[] = [];
  const missing: string[] = [];
  for (const { operator, file } of latest) {
    if (file == null) {
      missing.push(word(locale, "operator", operator));
    } else {
      loaded.push(
        t("cells.fileAsOf", {
          operator: word(locale, "operator", operator),
          date: day(locale, file.state),
        }),
      );
    }
  }
  return {
    loaded: loaded.length === 0 ? undefined : formatList(locale, loaded),
    missing: missing.length === 0 ? undefined : formatList(locale, missing),
  };
}

// The files the cells come from, once each: one, the station's operator's
// latest, as the API reads them today.
function sourcesOf(cells: StationCell[]): CellSource[] {
  const found = new Map<string, CellSource>();
  for (const { file } of cells) {
    if (!found.has(file.name)) {
      found.set(file.name, file);
    }
  }
  return [...found.values()];
}

// A day the API gives as YYYY-MM-DD.
function day(locale: Locale, value: string): string {
  return formatDate(locale, new Date(value));
}

function number(
  locale: Locale,
  value: number,
  unit: string,
  fractions = 2,
  grouping = true,
): string {
  return `${formatNumber(locale, value, {
    maximumFractionDigits: fractions,
    useGrouping: grouping,
  })} ${unit}`;
}

// Each value of a cell the page shows in its "other values", in the order of
// the columns of OFCOM's file.
const otherFields: {
  label: MessageKey;
  value: (locale: Locale, cell: StationCell) => string | undefined;
}[] = [
  { label: "cells.address", value: (_, cell) => text(cell.address) },
  { label: "cells.note", value: (_, cell) => text(cell.note) },
  { label: "cells.unit", value: (_, cell) => integer(cell.unit) },
  { label: "cells.standard", value: (_, cell) => integer(cell.standard) },
  {
    label: "cells.operator",
    value: (locale, cell) =>
      cell.operator === null
        ? undefined
        : word(locale, "operator", cell.operator),
  },
  {
    label: "sheet.position",
    value: (_, cell) => `LV95 ${cell.lv95.east}, ${cell.lv95.north}`,
  },
  {
    label: "cells.horizontalDiagram",
    value: (_, cell) => text(cell.horizontalDiagram),
  },
  {
    label: "cells.verticalDiagram",
    value: (_, cell) => text(cell.verticalDiagram),
  },
  {
    label: "cells.altitude",
    value: (locale, cell) =>
      cell.altitude === null ? undefined : number(locale, cell.altitude, "m"),
  },
  { label: "cells.canton", value: (_, cell) => text(cell.canton) },
  {
    label: "sheet.adaptive",
    value: (locale, cell) => yesNo(locale, cell.adaptive),
  },
  {
    label: "cells.powerLock",
    value: (locale, cell) => yesNo(locale, cell.powerLock),
  },
  { label: "cells.subArrays", value: (_, cell) => integer(cell.subArrays) },
  { label: "cells.pci", value: (_, cell) => integer(cell.pci) },
  {
    label: "cells.startOfOperation",
    value: (locale, cell) =>
      cell.startOfOperation === null
        ? undefined
        : day(locale, cell.startOfOperation),
  },
  {
    label: "sheet.limitValue",
    value: (locale, cell) =>
      cell.installationLimitValue === null
        ? undefined
        : `${formatNumber(locale, cell.installationLimitValue, {
            minimumFractionDigits: 1,
            maximumFractionDigits: 4,
          })} V/m`,
  },
  {
    label: "cells.dataSheet",
    value: (locale, cell) => {
      if (cell.dataSheetExemption !== null) {
        return word(locale, "cells.exempt", cell.dataSheetExemption);
      }
      return cell.dataSheetDate === null
        ? undefined
        : day(locale, cell.dataSheetDate);
    },
  },
  {
    label: "sheet.kind",
    value: (locale, cell) =>
      cell.kind === "unknown" ? undefined : word(locale, "kind", cell.kind),
  },
  {
    label: "cells.row",
    value: (locale, cell) =>
      translator(locale)("cells.rowOf", {
        row: String(cell.row),
        file: cell.file.name,
      }),
  },
];

function text(value: string): string | undefined {
  return value === "" ? undefined : value;
}

function integer(value: number | null): string | undefined {
  return value === null ? undefined : String(value);
}

function yesNo(locale: Locale, value: boolean | null): string | undefined {
  const t = translator(locale);
  return value === null ? undefined : t(value ? "cells.yes" : "cells.no");
}

const directions = [
  "direction.n",
  "direction.ne",
  "direction.e",
  "direction.se",
  "direction.s",
  "direction.sw",
  "direction.w",
  "direction.nw",
] as const satisfies readonly MessageKey[];

// Where a cell points: its azimuth and the nearest of the eight directions.
// An azimuth outside 0 to 360 is shown as given, without a direction.
export function directionText(
  locale: Locale,
  azimuth: number | null,
): { azimuth: number | undefined; text: string } {
  const t = translator(locale);
  if (azimuth === null || !Number.isFinite(azimuth)) {
    return { azimuth: undefined, text: t("sheet.unknown") };
  }
  const degrees = number(locale, azimuth, "", 1).trim();
  const name =
    azimuth >= 0 && azimuth <= 360
      ? directions[Math.round(azimuth / 45) % 8]
      : undefined;
  return {
    azimuth,
    text: name === undefined ? `${degrees}°` : `${degrees}° ${t(name)}`,
  };
}

function describeCell(locale: Locale, cell: StationCell): CellText {
  const t = translator(locale);
  const unknown = t("sheet.unknown");
  const direction = directionText(locale, cell.azimuth);
  return {
    key: `${cell.file.name}\n${cell.row}`,
    code: cell.code === "" ? unknown : cell.code,
    technology: cell.technology ?? t("cells.noTechnology"),
    band:
      cell.band === null
        ? t("cells.noBand")
        : t("cells.bandChip", { band: cell.band }),
    azimuth: direction.azimuth,
    direction: direction.text,
    height: cell.height === null ? unknown : number(locale, cell.height, "m"),
    frequency:
      cell.frequencyKHz === null
        ? unknown
        : // As OFCOM writes it, without a thousands separator.
          number(locale, cell.frequencyKHz / 1000, "MHz", 3, false),
    commissioned:
      cell.commissioned === null ? unknown : day(locale, cell.commissioned),
    since:
      cell.commissioned === null
        ? undefined
        : formatShortDate(locale, new Date(cell.commissioned)),
    distance:
      cell.distanceToStation > 0
        ? number(locale, cell.distanceToStation, "m", 1)
        : undefined,
    others: [],
  };
}

const technologyOrder = ["5G", "4G", "3G", "2G"];

// The order of groups: the newest technology first, then the lowest band; a
// value the site does not know yet after those, and one not given last.
function rank(cell: StationCell): [number, number] {
  const known =
    cell.technology === null ? -1 : technologyOrder.indexOf(cell.technology);
  const technology =
    known !== -1
      ? known
      : technologyOrder.length + (cell.technology === null ? 1 : 0);
  const band = Number(cell.band ?? Number.NaN);
  return [technology, Number.isNaN(band) ? Number.POSITIVE_INFINITY : band];
}

function groupTitle(locale: Locale, cell: StationCell): string {
  const t = translator(locale);
  const technology = cell.technology ?? t("cells.noTechnology");
  const band = cell.band === null ? t("cells.noBand") : `${cell.band} MHz`;
  return `${technology} · ${band}`;
}

// The cells grouped by technology and band, each group by direction; the
// values every cell shares, said once instead of on each line; and the
// labels of the values no cell gives, such as the columns Sunrise leaves
// empty, named once.
export function describeCells(
  locale: Locale,
  cells: StationCell[],
): { groups: CellGroup[]; common: CellValue[]; blank: MessageKey[] } {
  const unknown = translator(locale)("sheet.unknown");
  const common: CellValue[] = [];
  const blank: MessageKey[] = [];
  const differing: typeof otherFields = [];
  for (const field of otherFields) {
    const given = cells.map((cell) => field.value(locale, cell));
    const values = new Set(given);
    const [only] = values;
    if (given.every((value) => value === undefined)) {
      blank.push(field.label);
    } else if (cells.length > 1 && values.size === 1 && only !== undefined) {
      common.push({ label: field.label, value: only });
    } else {
      differing.push(field);
    }
  }

  const sorted = [...cells].sort((a, b) => {
    const [ta, ba] = rank(a);
    const [tb, bb] = rank(b);
    return (
      ta - tb ||
      ba - bb ||
      // Values of the same rank, such as two the site does not know yet,
      // stay apart, so that each group is one run of cells.
      (a.technology ?? "").localeCompare(b.technology ?? "") ||
      (a.band ?? "").localeCompare(b.band ?? "") ||
      (a.azimuth ?? Number.POSITIVE_INFINITY) -
        (b.azimuth ?? Number.POSITIVE_INFINITY) ||
      a.code.localeCompare(b.code) ||
      a.row - b.row
    );
  });
  const groups: CellGroup[] = [];
  for (const cell of sorted) {
    const title = groupTitle(locale, cell);
    let group = groups.at(-1);
    if (group?.title !== title) {
      group = { title, cells: [] };
      groups.push(group);
    }
    group.cells.push({
      ...describeCell(locale, cell),
      others: differing.map((field) => ({
        label: field.label,
        value: field.value(locale, cell) ?? unknown,
      })),
    });
  }
  return { groups, common, blank };
}

// "1 cell", "12 cells".
export function cellCount(locale: Locale, count: number): string {
  const t = translator(locale);
  return count === 1
    ? t("cells.countOne")
    : t("cells.countOther", { count: formatNumber(locale, count) });
}

// "Swisscom's file as of 12 October 2026, received on 4 December 2026".
export function sourceText(
  locale: Locale,
  file: Pick<CellFile, "operator" | "state" | "received">,
): string {
  const t = translator(locale);
  return t("cells.file", {
    operator: word(locale, "operator", file.operator),
    state: day(locale, file.state),
    received: day(locale, file.received),
  });
}

// A direction of a station's cells, as its sheet lists them: an azimuth some
// of them give, or none for those that give none.
export interface DirectionChoice {
  // "10", or "none".
  key: string;
  azimuth: number | undefined;
  // "10° N", or that none is stated.
  label: string;
  count: number;
}

export function directionKey(cell: Pick<CellText, "azimuth">): string {
  return cell.azimuth === undefined ? "none" : String(cell.azimuth);
}

// The directions of the cells, by azimuth, those without one last.
export function cellDirections(
  locale: Locale,
  groups: CellGroup[],
): DirectionChoice[] {
  const t = translator(locale);
  const found = new Map<string, DirectionChoice>();
  for (const cell of groups.flatMap((group) => group.cells)) {
    const key = directionKey(cell);
    const known = found.get(key);
    if (known) {
      known.count += 1;
    } else {
      found.set(key, {
        key,
        azimuth: cell.azimuth,
        label:
          cell.azimuth === undefined
            ? t("sheet.noDirection")
            : directionText(locale, cell.azimuth).text,
        count: 1,
      });
    }
  }
  return [...found.values()].sort(
    (a, b) =>
      (a.azimuth ?? Number.POSITIVE_INFINITY) -
      (b.azimuth ?? Number.POSITIVE_INFINITY),
  );
}

// The cells grouped by technology alone, in the order of `groups`, keeping
// only those of one direction when one is chosen.
export function cellsByTechnology(
  groups: CellGroup[],
  direction: string | undefined,
): { technology: string; cells: CellText[] }[] {
  const result: { technology: string; cells: CellText[] }[] = [];
  for (const cell of groups.flatMap((group) => group.cells)) {
    if (direction !== undefined && directionKey(cell) !== direction) {
      continue;
    }
    let group = result.find((one) => one.technology === cell.technology);
    if (!group) {
      group = { technology: cell.technology, cells: [] };
      result.push(group);
    }
    group.cells.push(cell);
  }
  return result;
}
