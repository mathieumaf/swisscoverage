// The period the page of changes compares, from its address. A day is written
// YYYY-MM-DD and is one in Switzerland, as the API reads it (decision 52);
// days written so sort as text does.

export interface Period {
  from: string;
  to: string;
}

// The days of the archive's first and latest snapshots.
export interface Archive {
  first: string;
  latest: string;
}

// How long a period the page shows first, in days.
const defaultLength = 30;

// The day in Switzerland of a moment, such as a snapshot's publication.
export function swissDay(moment: Date): string {
  const parts = new Intl.DateTimeFormat("en", {
    timeZone: "Europe/Zurich",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).formatToParts(moment);
  const part = (type: string) =>
    parts.find((candidate) => candidate.type === type)?.value ?? "";
  return `${part("year")}-${part("month")}-${part("day")}`;
}

export function addDays(day: string, count: number): string {
  const moment = new Date(`${day}T00:00:00Z`);
  moment.setUTCDate(moment.getUTCDate() + count);
  return moment.toISOString().slice(0, 10);
}

// A day that exists, or undefined: the address comes from whoever shared it.
function readDay(value: string | null): string | undefined {
  if (value === null || !/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return undefined;
  }
  const moment = new Date(`${value}T00:00:00Z`);
  return !Number.isNaN(moment.getTime()) &&
    moment.toISOString().startsWith(value)
    ? value
    : undefined;
}

function within(day: string, { first, latest }: Archive): string {
  return day < first ? first : day > latest ? latest : day;
}

// The period an address names, always one the archive holds: a day outside it
// becomes its nearest, two days in the wrong order are swapped, and what is
// missing or is not a day is the default, the last 30 days. The page says
// which days it compares.
export function readPeriod(search: URLSearchParams, archive: Archive): Period {
  const to = within(readDay(search.get("to")) ?? archive.latest, archive);
  const from = within(
    readDay(search.get("from")) ?? addDays(to, -defaultLength),
    archive,
  );
  return from <= to ? { from, to } : { from: to, to: from };
}

// The periods one click away, each up to the latest snapshot: those shorter
// than the archive, then all of it.
export function shortcuts(
  archive: Archive,
): { key: "week" | "month" | "all"; from: string }[] {
  return [
    { key: "week" as const, from: addDays(archive.latest, -7) },
    { key: "month" as const, from: addDays(archive.latest, -defaultLength) },
    { key: "all" as const, from: archive.first },
  ].filter(({ key, from }) => key === "all" || from > archive.first);
}
