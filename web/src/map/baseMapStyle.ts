import type {
  LayerSpecification,
  RasterLayerSpecification,
  StyleSpecification,
} from "maplibre-gl";
import type { Locale } from "../i18n/locales";
import type { Theme } from "../theme";
import { localizeLabel } from "./stations";

// The styles of the base map, as data: which one each theme draws, how the
// dark one is retouched, and what the site's own layers keep when the theme
// changes. MapLibre itself is called from basemap.ts.

// OpenFreeMap's Liberty style, and its Dark style in the dark theme
// (docs/data-sources.md). Both draw the same tiles with the same sprites
// and fonts.
export const baseMapStyles: Record<Theme, string> = {
  light: "https://tiles.openfreemap.org/styles/liberty",
  dark: "https://tiles.openfreemap.org/styles/dark",
};

// What the map is drawn on when the base map's style cannot be loaded: a plain
// background, so that the stations stay on screen.
export function fallbackStyle(theme: Theme): StyleSpecification {
  return {
    version: 8,
    sources: {},
    layers: [
      {
        id: "background",
        type: "background",
        paint: {
          "background-color": theme === "dark" ? "#16181c" : "#e8eaed",
        },
      },
    ],
  };
}

// The base map's labels in the page's language, where OpenStreetMap has it.
export function localizeBaseMap(
  style: StyleSpecification,
  locale: Locale,
): StyleSpecification {
  return {
    ...style,
    layers: style.layers.map((layer) =>
      layer.type === "symbol" && layer.layout?.["text-field"]
        ? {
            ...layer,
            layout: {
              ...layer.layout,
              "text-field": localizeLabel(layer.layout["text-field"], locale),
            },
          }
        : layer,
    ),
  };
}

// The Dark style draws water, roads and borders a few shades from its
// black background: under the stations, Switzerland can no longer be made
// out. These colours, on the site's dark surfaces, set lakes, rivers,
// glaciers, buildings, roads, railways, borders and names apart, and stay
// dark enough for the operators' colours to stand out. A layer the style
// renames or drops keeps its own colours.
const background = "#16181c";
const road = "#2b2e34";
const majorRoad = "#3a3e45";
const label = "#a3a9b3";
const darkRetouch: Record<string, Record<string, unknown>> = {
  background: { "background-color": background },
  water: { "fill-color": "#1e2b3c" },
  waterway: { "line-color": "#1e2b3c" },
  water_name: { "text-color": "#6d85a3", "text-halo-color": background },
  landcover_glacier: { "fill-color": "#262c34" },
  landuse_residential: { "fill-color": "#1d2025" },
  landuse_park: { "fill-color": "#1a221c" },
  building: { "fill-color": "#24272d", "fill-outline-color": "#30343b" },
  "aeroway-area": { "fill-color": "#1c1f24" },
  "aeroway-taxiway": { "line-color": road },
  "aeroway-runway": { "line-color": majorRoad },
  road_area_pier: { "fill-color": background },
  road_pier: { "line-color": background },
  highway_path: { "line-color": "#33373e" },
  highway_minor: { "line-color": road },
  highway_major_inner: { "line-color": "#30343a" },
  highway_major_subtle: { "line-color": majorRoad },
  highway_motorway_inner: {
    "line-color": [
      "interpolate",
      ["linear"],
      ["zoom"],
      5.8,
      "hsla(0,0%,85%,0.53)",
      6,
      "#3d4249",
    ],
  },
  highway_motorway_subtle: { "line-color": "#2f3238" },
  railway: { "line-color": "#40444b" },
  railway_minor: { "line-color": "#40444b" },
  railway_transit: { "line-color": "#40444b" },
  railway_dashline: { "line-color": background },
  railway_minor_dashline: { "line-color": background },
  railway_transit_dashline: { "line-color": background },
  highway_name_other: {
    "text-color": "#8a9099",
    "text-halo-color": background,
  },
  highway_name_motorway: { "text-color": "#8a9099" },
  boundary_state: { "line-color": "#454a52" },
  "boundary_country_z0-4": { "line-color": "#6b7079" },
  "boundary_country_z5-": { "line-color": "#6b7079" },
  ...Object.fromEntries(
    [
      "place_other",
      "place_suburb",
      "place_village",
      "place_town",
      "place_city",
      "place_city_large",
      "place_state",
      "place_country_other",
      "place_country_minor",
      "place_country_major",
    ].map((id) => [
      id,
      { "text-color": label, "text-halo-color": "rgba(15, 17, 21, 0.8)" },
    ]),
  ),
};

// Liberty's relief, up to zoom 7, darkened: the Alps and the Jura show
// before the stations' groups cover them.
const relief: RasterLayerSpecification = {
  id: "natural_earth",
  type: "raster",
  source: "ne2_shaded",
  maxzoom: 7,
  paint: {
    "raster-opacity": [
      "interpolate",
      ["exponential", 1.5],
      ["zoom"],
      0,
      0.6,
      6,
      0.1,
    ],
    "raster-brightness-max": 0.35,
    "raster-saturation": -0.5,
  },
};

export function retouchDark(style: StyleSpecification): StyleSpecification {
  const layers = style.layers.map((layer) => {
    const paint = darkRetouch[layer.id];
    return paint && layer.type !== "raster"
      ? ({
          ...layer,
          paint: { ...layer.paint, ...paint },
        } as LayerSpecification)
      : layer;
  });
  const hasRelief =
    Object.hasOwn(style.sources, relief.source) &&
    !layers.some((layer) => layer.id === relief.id);
  if (hasRelief) {
    const above = layers.findIndex((layer) => layer.type === "background");
    layers.splice(above + 1, 0, relief);
  }
  return { ...style, layers };
}

// The style of the next theme, with what the site draws on the previous
// one: the sources the base map does not have, the layers drawn from them,
// in their order, over the next base map. `restyle` gives those layers
// their colours in the next theme.
export function carryOver(
  previous: StyleSpecification,
  next: StyleSpecification,
  restyle: (layer: LayerSpecification) => LayerSpecification,
): StyleSpecification {
  const own = Object.fromEntries(
    Object.entries(previous.sources).filter(
      ([id]) => !Object.hasOwn(next.sources, id),
    ),
  );
  const layers = previous.layers
    .filter((layer) => "source" in layer && Object.hasOwn(own, layer.source))
    .map(restyle);
  return {
    ...next,
    sources: { ...next.sources, ...own },
    layers: [...next.layers, ...layers],
  };
}
