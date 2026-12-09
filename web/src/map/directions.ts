import type { ExpressionSpecification } from "maplibre-gl";
import type { Theme } from "../theme";
import { type Operator, operatorColors } from "./stations";

// The directions of the cells on the map, from zoom 12: a sector per
// station and azimuth, in its operator's colour. A direction is where some of
// a station's cells point, nothing more: the file does not say which cells
// share an antenna (decision 40), nor how wide a beam is, so every sector has
// the same width and length.
//
// The tiles hold a point per cell (decision 49). The map groups the cells it
// has loaded, those its filters keep, into directions in the browser, so
// that a filter by band or technology stays exact.

// What a direction keeps of its cells.
export interface DirectionProperties {
  operator: string;
  // The station the cells belong to, or why they have none.
  stationId?: string;
  noStation?: string;
  azimuth: number;
}

export interface DirectionFeature {
  type: "Feature";
  geometry: { type: "Point"; coordinates: [number, number] };
  properties: DirectionProperties;
}

// A cell as MapLibre gives it back from the tiles' layer `cells`.
export interface CellFeature {
  geometry: { type: string; coordinates?: unknown };
  properties: Record<string, unknown> | null;
}

// Cells without a station 1 m apart or less point from one place: about
// 1 m, in degrees, which is finer than the tiles' grid at zoom 14.
const positionDigits = 5;

// The directions of the cells: one per operator, station and azimuth, drawn
// from the station's point, where the map and the sheet show the station;
// for cells without a station, one per operator, position and azimuth, drawn
// from their own position. A cell two tiles hold near their common edge
// falls into the same direction. `stationAt` gives a station's point, or
// nothing for a station the browser does not know (the stations and the
// tiles are read minutes apart): its cells are then drawn from the first
// one's position.
export function groupDirections(
  cells: CellFeature[],
  stationAt: (id: string) => [number, number] | undefined = () => undefined,
): {
  type: "FeatureCollection";
  features: DirectionFeature[];
} {
  const found = new Map<string, DirectionFeature>();
  const seen = new Set<string>();
  for (const cell of cells) {
    const properties = cell.properties ?? {};
    const { operator, azimuth, stationId, noStation, file, received, row } =
      properties;
    if (typeof operator !== "string" || typeof azimuth !== "number") {
      continue;
    }
    // A station's direction needs no cell's geometry, which MapLibre decodes
    // only when it is read: in a city at zoom 12, that is most of the work.
    let key: string | undefined;
    if (typeof stationId === "string") {
      key = `${operator}\n${stationId}\n${azimuth}`;
      if (found.has(key)) {
        continue;
      }
    }
    let position =
      typeof stationId === "string" ? stationAt(stationId) : undefined;
    if (position === undefined) {
      const coordinates = cell.geometry.coordinates;
      if (
        cell.geometry.type !== "Point" ||
        !Array.isArray(coordinates) ||
        typeof coordinates[0] !== "number" ||
        typeof coordinates[1] !== "number"
      ) {
        continue;
      }
      position = [
        Number(coordinates[0].toFixed(positionDigits)),
        Number(coordinates[1].toFixed(positionDigits)),
      ];
    }
    if (key === undefined) {
      // While MapLibre keeps a parent tile beside its children, the same cell
      // comes at two resolutions, a metre or so apart: its file, the day it
      // was received and its row name it.
      const name = `${String(file)}\n${String(received)}\n${String(row)}`;
      if (seen.has(name)) {
        continue;
      }
      seen.add(name);
      key = `${operator}\n\n${position[0]}\n${position[1]}\n${azimuth}`;
      if (found.has(key)) {
        continue;
      }
    }
    found.set(key, {
      type: "Feature",
      geometry: { type: "Point", coordinates: position },
      properties: {
        operator,
        ...(typeof stationId === "string"
          ? { stationId }
          : { noStation: String(noStation) }),
        azimuth,
      },
    });
  }
  return { type: "FeatureCollection", features: [...found.values()] };
}

// How long a sector is drawn: the same length on the ground, as the map's
// features are, so that zooming out draws the sectors smaller rather than
// over one another. It says nothing of how far the cells reach (the file
// does not say): it is long enough to read a direction at zoom 14, short
// enough that a city's sectors do not cover it. On the screen, a sector is
// never shorter than the shortest whose direction can be read, nor longer
// than its image: below and above the zooms between, it is longer or
// shorter on the ground.
const sectorMetres = 60;
export const sectorMinRadius = 14;
export const sectorMaxRadius = 96;
// Metres per pixel of the screen at zoom 0, at Switzerland's middle latitude:
// MapLibre's tiles are 512 pixels wide. From 45.8° to 47.8° N, a sector's
// length on the ground differs from this by 4 % or less.
const metresPerPixel =
  (40_075_016.686 * Math.cos((46.8 * Math.PI) / 180)) / 512;

// The image of a sector: its apex at the image's centre, pointing up, so
// that MapLibre turns it about the cells' position by their azimuth. Drawn
// once per operator, filled or hollow, at twice the size it shows at.
export const sectorPixelRatio = 2;
// The sector's radius, the outline's width and the room around it, in pixels
// of the image: the image is the longest sector the map draws.
const sectorRadius = sectorMaxRadius * sectorPixelRatio;
const outlineWidth = 4;
const padding = 4;
// Half the sector's angle: the same for every direction, since the file gives
// no beam width.
export const sectorHalfAngle = 25;
// How opaque the fill is: enough to see the operator, not to hide the map or
// the other sectors.
const fillOpacity = 0.3;
const hollowOpacity = 0.7;

export function sectorImageName(operator: Operator, hollow: boolean): string {
  return `sector-${operator}${hollow ? "-hollow" : ""}`;
}

function rgb(hex: string): [number, number, number] {
  const value = Number.parseInt(hex.slice(1), 16);
  return [(value >> 16) & 255, (value >> 8) & 255, value & 255];
}

// The inside of what the map draws hollow, for cells no public site has: the
// colour of the theme's page, white or near black, as `--hollow` in
// global.css.
export const hollowColors: Record<Theme, string> = {
  light: "#ffffff",
  dark: "#0f1115",
};

// A sector in an operator's colour: a translucent fill and an opaque outline;
// hollow, the fill is the theme's hollow colour.
export function sectorImage(
  color: string,
  hollow: boolean,
  theme: Theme,
): { width: number; height: number; data: Uint8ClampedArray } {
  const size = 2 * (sectorRadius + padding);
  const data = new Uint8ClampedArray(size * size * 4);
  const centre = size / 2;
  const angle = (sectorHalfAngle * Math.PI) / 180;
  const sin = Math.sin(angle);
  const cos = Math.cos(angle);
  const stroke = rgb(color);
  const fill = hollow ? rgb(hollowColors[theme]) : stroke;
  const fillAlpha = hollow ? hollowOpacity : fillOpacity;
  for (let row = 0; row < size; row++) {
    for (let column = 0; column < size; column++) {
      const x = Math.abs(column + 0.5 - centre);
      const y = centre - (row + 0.5);
      // Negative inside; the outline lies just inside the edge.
      const distance = sectorDistance(x, y, sin, cos, sectorRadius);
      const inside = clamp(0.5 - distance);
      const edge = clamp(
        outlineWidth / 2 + 0.5 - Math.abs(distance + outlineWidth / 2),
      );
      const fillCover = inside * fillAlpha * (1 - edge);
      const alpha = edge + fillCover;
      const offset = (row * size + column) * 4;
      if (alpha <= 0) {
        continue;
      }
      // The outline over the fill, in straight (not premultiplied) colour.
      for (let channel = 0; channel < 3; channel++) {
        data[offset + channel] =
          ((stroke[channel] ?? 0) * edge + (fill[channel] ?? 0) * fillCover) /
          alpha;
      }
      data[offset + 3] = 255 * alpha;
    }
  }
  return { width: size, height: size, data };
}

function clamp(value: number): number {
  return Math.min(1, Math.max(0, value));
}

// Every sector image: each operator, filled and hollow, in a theme.
export function sectorImages(theme: Theme): {
  name: string;
  image: ReturnType<typeof sectorImage>;
}[] {
  return (Object.keys(operatorColors) as Operator[]).flatMap((operator) =>
    [false, true].map((hollow) => ({
      name: sectorImageName(operator, hollow),
      image: sectorImage(operatorColors[operator], hollow, theme),
    })),
  );
}

// The signed distance from a point to a sector of a circle centred on the
// origin, pointing up, of half-angle with this sine and cosine: negative
// inside. After Inigo Quilez's `sdPie`, for x >= 0.
export function sectorDistance(
  x: number,
  y: number,
  sin: number,
  cos: number,
  radius: number,
): number {
  const fromCircle = Math.hypot(x, y) - radius;
  const along = Math.max(0, Math.min(x * sin + y * cos, radius));
  const fromSide = Math.hypot(x - sin * along, y - cos * along);
  const side = Math.sign(cos * x - sin * y);
  return Math.max(fromCircle, fromSide * side);
}

// How long a sector is drawn, in pixels of the screen, at a zoom: its
// length on the ground, within the shortest and the longest.
export function sectorRadiusAt(zoom: number): number {
  const radius = (sectorMetres * 2 ** zoom) / metresPerPixel;
  return Math.min(sectorMaxRadius, Math.max(sectorMinRadius, radius));
}

// The zoom at which a sector this long on the screen is `sectorMetres` long
// on the ground.
function zoomFor(radius: number): number {
  return Math.log2((radius * metresPerPixel) / sectorMetres);
}

// The `icon-size` of the layer, as `sectorRadiusAt` says: constant up to the
// zoom where the shortest sector is `sectorMetres` long, then doubling with
// each zoom up to the longest. MapLibre interpolates the size between two
// zooms with the same base 2, so the length on the ground stays the same.
export function sectorSize(): ExpressionSpecification {
  const scale = sectorPixelRatio / sectorRadius;
  return [
    "interpolate",
    ["exponential", 2],
    ["zoom"],
    zoomFor(sectorMinRadius),
    sectorMinRadius * scale,
    zoomFor(sectorMaxRadius),
    sectorMaxRadius * scale,
  ];
}

// Whether a point, this far right (dx) and down (dy) from a sector's apex in
// pixels, falls inside the sector drawn along this azimuth with this radius.
// The azimuth is as drawn on the screen, north up.
export function inSector(
  dx: number,
  dy: number,
  azimuth: number,
  radius: number,
): boolean {
  if (Math.hypot(dx, dy) > radius) {
    return false;
  }
  const bearing = (Math.atan2(dx, -dy) * 180) / Math.PI;
  const difference = Math.abs(
    ((((bearing - azimuth) % 360) + 540) % 360) - 180,
  );
  return difference <= sectorHalfAngle;
}
