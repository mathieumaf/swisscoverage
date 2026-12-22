// The layout of the map on a phone: the search and the filters at the top, a
// station's sheet at the bottom, and the map between them.

// The room the search and the filters take at the top, in pixels.
export const phoneTop = 124;
// The room the map's controls take at the bottom right, above a sheet at rest.
export const phoneControls = { width: 72, height: 124 };
// The room a station's sheet takes at rest, about, and the most a sheet takes
// at rest and once pulled up, as shares of the screen's height.
export const phoneSheet = 196;
export const phoneRestShare = 0.45;
export const phoneFullShare = 0.65;

export function isPhone(): boolean {
  return window.matchMedia("(max-width: 640px)").matches;
}

// How far the map must move up for a point at `y` to be seen above a sheet, on
// a map of that height, both in pixels: 0 when it is seen already, else what
// brings it to the middle of what stays visible.
export function revealShift(y: number, height: number, sheet: number): number {
  const bottom = height - sheet;
  const margin = 28;
  if (y >= phoneTop + margin && y <= bottom - margin) {
    return 0;
  }
  return Math.round(y - (phoneTop + bottom) / 2);
}

// Whether a sheet stands pulled up after a drag of `up` pixels: a short drag
// leaves it as it was.
export function expandedAfter(expanded: boolean, up: number): boolean {
  return Math.abs(up) < 32 ? expanded : up > 0;
}
