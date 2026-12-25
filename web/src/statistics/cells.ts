import type { components } from "../api/schema";
import type { Technology } from "../map/stations";

// What the bars of cells per operator draw (decision 56), from
// GET /v1/cells/counts.

export type CellCounts = components["schemas"]["CellCounts"];
type Counted = CellCounts["operators"][number];

// The cells of one technology, or those that state none.
export interface Part {
  technology: Technology | undefined;
  cells: number;
  color: string;
}

export interface OperatorCells {
  operator: Counted["operator"];
  // Null when the operator's file is missing: its cells are then unknown.
  file: Counted["file"];
  cells: number;
  // Only those with a cell. They add up to cells.
  parts: Part[];
}

export function operatorCells(counts: CellCounts | undefined): OperatorCells[] {
  return (counts?.operators ?? []).map(({ operator, file, technologies }) => {
    const cells = file?.cells ?? 0;
    const stated = technologies.reduce((sum, one) => sum + one.cells, 0);
    const parts: Part[] = [
      ...technologies.map(({ value, cells }) => ({
        technology: value,
        cells,
        color: `var(--generation-${value.toLowerCase()})`,
      })),
      {
        technology: undefined,
        cells: cells - stated,
        color: "var(--muted)",
      },
    ];
    return {
      operator,
      file,
      cells,
      parts: parts.filter((part) => part.cells > 0),
    };
  });
}
