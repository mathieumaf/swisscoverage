import type { components } from "../api/schema";
import { operators } from "./filters";
import type { Operator, State } from "./stations";

// What changed between two days (decision 52), as the page of changes shows
// it: the period its address names, the groups of changes, and what the
// visitor chose to see. No browser and no request here.

export type ChangeCollection = components["schemas"]["ChangeCollection"];
export type ChangeSummary = components["schemas"]["ChangeSummary"];
type OperatorChanges = components["schemas"]["OperatorChanges"];

// The kinds of change, in the order the page shows them. They differ from the
// API's in one way: a site that moved and has another value that differs is
// counted with those that changed, so that `moved` holds the sites of which
// nothing but the position differs. Nearly all are corrections of a metre or
// two, by the thousand on some days: they are hidden until asked for.
export const changeGroups = [
  "appeared",
  "disappeared",
  "changed",
  "moved",
] as const;
export type ChangeGroup = (typeof changeGroups)[number];
const shownFirst: ChangeGroup[] = ["appeared", "disappeared", "changed"];

// One symbol per group: a colour and a shape, since a colour alone would not
// tell them apart for everyone. The colours are not an operator's; they pass
// the usual checks (contrast, colour blindness) on both base maps. The path
// is drawn in white in a square of 24, on the map and beside the list.
export const changeSymbols: Record<
  ChangeGroup,
  { color: string; path: string }
> = {
  appeared: { color: "#2f9e44", path: "M12 7v10M7 12h10" },
  disappeared: { color: "#b5305c", path: "M7 12h10" },
  changed: { color: "#6366f1", path: "M12 7.5l4.8 8.3H7.2Z" },
  moved: { color: "#6b7280", path: "M7 12h9M12.5 8l4 4-4 4" },
};

// A site that is not the same on the two days.
export interface ChangedSite {
  id: string;
  name: string;
  operator: Operator;
  group: ChangeGroup;
  coordinates: [number, number];
  before: State | undefined;
  after: State | undefined;
  // Where it was before it moved: its identifier then, and how far, in metres.
  movedFrom: { id: string; distance: number } | undefined;
}

export function toChangedSites(collection: ChangeCollection): ChangedSite[] {
  return collection.features.map(({ id, geometry, properties }) => ({
    id,
    name: properties.name,
    operator: properties.operator,
    group:
      properties.change === "moved" && properties.differences.length > 0
        ? "changed"
        : properties.change,
    coordinates: [geometry.coordinates[0] ?? 0, geometry.coordinates[1] ?? 0],
    before: properties.before,
    after: properties.after,
    movedFrom: properties.movedFrom && {
      id: properties.movedFrom.id,
      distance: properties.movedFrom.distance,
    },
  }));
}

// How many sites of the operators kept are in each group, from the API's
// counts.
export function countGroups(
  counts: OperatorChanges[],
  kept: Set<Operator>,
): Record<ChangeGroup, number> {
  const total = { appeared: 0, disappeared: 0, changed: 0, moved: 0 };
  for (const operator of counts) {
    if (keeps(kept, operators, operator.value)) {
      total.appeared += operator.appeared;
      total.disappeared += operator.disappeared;
      total.changed += operator.changed + operator.movedAndChanged;
      total.moved += operator.moved - operator.movedAndChanged;
    }
  }
  return total;
}

// What the visitor chose to see.
export interface ChangeFilters {
  groups: Set<ChangeGroup>;
  operators: Set<Operator>;
}

export function defaultChangeFilters(): ChangeFilters {
  return { groups: new Set(shownFirst), operators: new Set(operators) };
}

// A vocabulary whose every value is kept lets every site through, even one
// with a value the contract added after this code was written.
function keeps<T>(kept: Set<T>, vocabulary: readonly T[], value: T): boolean {
  return kept.size === vocabulary.length || kept.has(value);
}

export function matchesChange(
  site: ChangedSite,
  filters: ChangeFilters,
): boolean {
  return (
    keeps(filters.groups, changeGroups, site.group) &&
    keeps(filters.operators, operators, site.operator)
  );
}

// The filters an address names, one parameter each, as on the map of every
// station. A value that is not known is ignored: the address comes from
// whoever shared it.
export function readChangeFilters(search: URLSearchParams): ChangeFilters {
  const read = <T extends string>(
    name: string,
    vocabulary: readonly T[],
    absent: Set<T>,
  ): Set<T> => {
    const values = search.get(name)?.split(",");
    return values === undefined
      ? absent
      : new Set(vocabulary.filter((value) => values.includes(value)));
  };
  const absent = defaultChangeFilters();
  return {
    groups: read("change", changeGroups, absent.groups),
    operators: read("operator", operators, absent.operators),
  };
}

// Writes the filters into the parameters of an address, and leaves the others
// as they are. What the page shows by default has no parameter.
export function writeChangeFilters(
  filters: ChangeFilters,
  search: URLSearchParams,
): void {
  const write = <T extends string>(
    name: string,
    vocabulary: readonly T[],
    absent: Set<T>,
    kept: Set<T>,
  ) => {
    const values = vocabulary.filter((value) => kept.has(value));
    if (
      values.length === absent.size &&
      values.every((value) => absent.has(value))
    ) {
      search.delete(name);
    } else {
      search.set(name, values.join(","));
    }
  };
  const absent = defaultChangeFilters();
  write("change", changeGroups, absent.groups, filters.groups);
  write("operator", operators, absent.operators, filters.operators);
}

// The part of the map in view, in degrees.
export interface View {
  west: number;
  south: number;
  east: number;
  north: number;
}

// The sites in view: all of them while there is no map to look at.
export function inView(
  sites: ChangedSite[],
  view: View | undefined,
): ChangedSite[] {
  return view === undefined
    ? sites
    : sites.filter(
        ({ coordinates: [longitude, latitude] }) =>
          longitude >= view.west &&
          longitude <= view.east &&
          latitude >= view.south &&
          latitude <= view.north,
      );
}
