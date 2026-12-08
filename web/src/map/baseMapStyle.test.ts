import { describe, expect, test } from "bun:test";
import type { LayerSpecification, StyleSpecification } from "maplibre-gl";
import { carryOver, localizeBaseMap, retouchDark } from "./baseMapStyle";

// A base map as OpenFreeMap's styles are made: written here, with only the
// layers the tests need.
function baseMap(layers: LayerSpecification[]): StyleSpecification {
  return {
    version: 8,
    sources: {
      openmaptiles: { type: "vector", url: "https://example.test/planet" },
      ne2_shaded: { type: "raster", tiles: ["https://example.test/{z}"] },
    },
    layers,
  };
}

const dark = baseMap([
  {
    id: "background",
    type: "background",
    paint: { "background-color": "#0c0c0c" },
  },
  {
    id: "water",
    type: "fill",
    source: "openmaptiles",
    "source-layer": "water",
    paint: { "fill-color": "#1b1b1d", "fill-antialias": false },
  },
  {
    id: "a_layer_the_site_does_not_know",
    type: "line",
    source: "openmaptiles",
    "source-layer": "transportation",
    paint: { "line-color": "#181818" },
  },
  {
    id: "place_city",
    type: "symbol",
    source: "openmaptiles",
    "source-layer": "place",
    layout: { "text-field": ["coalesce", ["get", "name_en"], ["get", "name"]] },
    paint: { "text-color": "#656565" },
  },
]);

describe("retouchDark", () => {
  test("lightens the layers it knows and keeps their other paint", () => {
    const water = retouchDark(dark).layers.find(
      (layer) => layer.id === "water",
    );
    expect(water?.type === "fill" && water.paint).toEqual({
      "fill-color": "#1e2b3c",
      "fill-antialias": false,
    });
  });

  test("leaves a layer it does not know as the style draws it", () => {
    const unknown = retouchDark(dark).layers.find(
      (layer) => layer.id === "a_layer_the_site_does_not_know",
    );
    expect(unknown).toEqual(dark.layers[2] as LayerSpecification);
  });

  test("draws Liberty's relief right over the background, once", () => {
    const ids = retouchDark(dark).layers.map((layer) => layer.id);
    expect(ids.slice(0, 3)).toEqual(["background", "natural_earth", "water"]);
    const again = retouchDark(retouchDark(dark)).layers.map(
      (layer) => layer.id,
    );
    expect(again.filter((id) => id === "natural_earth")).toHaveLength(1);
  });

  test("draws no relief when the style has no source for it", () => {
    const { ne2_shaded: _, ...sources } = dark.sources;
    const ids = retouchDark({ ...dark, sources }).layers.map(
      (layer) => layer.id,
    );
    expect(ids).not.toContain("natural_earth");
  });
});

describe("localizeBaseMap", () => {
  test("writes the labels in the page's language", () => {
    const city = localizeBaseMap(dark, "de").layers.find(
      (layer) => layer.id === "place_city",
    );
    expect(city?.type === "symbol" && city.layout?.["text-field"]).toEqual([
      "coalesce",
      ["get", "name:de"],
      ["get", "name"],
    ]);
  });
});

describe("carryOver", () => {
  // The site's sources and layers, over the light base map.
  const light = baseMap([
    {
      id: "background",
      type: "background",
      paint: { "background-color": "#f8f4f0" },
    },
    {
      id: "park",
      type: "fill",
      source: "openmaptiles",
      "source-layer": "park",
    },
  ]);
  const drawn: StyleSpecification = {
    ...light,
    sources: {
      ...light.sources,
      stations: {
        type: "geojson",
        data: { type: "FeatureCollection", features: [] },
      },
      cells: {
        type: "vector",
        tiles: ["http://127.0.0.1:8080/v1/cells/tiles/{z}/{x}/{y}"],
      },
    },
    layers: [
      ...light.layers,
      {
        id: "cell-dots",
        type: "circle",
        source: "cells",
        "source-layer": "cells",
      },
      {
        id: "clusters",
        type: "circle",
        source: "stations",
        paint: { "circle-color": "#16181c", "circle-opacity": 0.85 },
      },
    ],
  };

  test("keeps the site's sources and layers, in order, over the next base map", () => {
    const next = carryOver(drawn, dark, (layer) => layer);
    expect(Object.keys(next.sources).sort()).toEqual([
      "cells",
      "ne2_shaded",
      "openmaptiles",
      "stations",
    ]);
    expect(next.layers.map((layer) => layer.id)).toEqual([
      ...dark.layers.map((layer) => layer.id),
      "cell-dots",
      "clusters",
    ]);
  });

  test("drops the previous base map's layers", () => {
    const ids = carryOver(drawn, dark, (layer) => layer).layers.map(
      (layer) => layer.id,
    );
    expect(ids).not.toContain("park");
    expect(ids.filter((id) => id === "background")).toHaveLength(1);
  });

  test("gives the site's layers their colours in the next theme", () => {
    const next = carryOver(drawn, dark, (layer) =>
      layer.id === "clusters" && layer.type === "circle"
        ? { ...layer, paint: { ...layer.paint, "circle-color": "#eceef1" } }
        : layer,
    );
    const clusters = next.layers.find((layer) => layer.id === "clusters");
    expect(clusters?.type === "circle" && clusters.paint).toEqual({
      "circle-color": "#eceef1",
      "circle-opacity": 0.85,
    });
  });
});
