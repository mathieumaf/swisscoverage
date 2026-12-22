import {
  AttributionControl,
  type ExpressionSpecification,
  type FilterSpecification,
  type GeoJSONSource,
  GeolocateControl,
  type LayerSpecification,
  Map as MapLibreMap,
  NavigationControl,
  type StyleSpecification,
} from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { browserTimeoutMs, createApiClient } from "../api/client";
import { formatNumber, type Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import { currentTheme, onThemeChange, type Theme } from "../theme";
import { loadBaseMap, switchBaseMap } from "./basemap";
import { CellsLegend } from "./CellsLegend";
import {
  cellFilter,
  cellZoom,
  clusterMaxZoom,
  keepsStation,
  positionColor,
  positionFilter,
  tileBounds,
  tileMaxZoom,
  tileMinZoom,
  tileUrl,
} from "./cellLayers";
import { foldCredits, foldCreditsSoon, mapCredits } from "./credits";
import {
  groupDirections,
  hollowColors,
  inSector,
  sectorImages,
  sectorPixelRatio,
  sectorRadiusAt,
  sectorSize,
} from "./directions";
import { FilterChips } from "./FilterChips";
import {
  allFilters,
  type Filters,
  hasMapPosition,
  including,
  isEveryStationShown,
  matches,
  readFilters,
  writeFilters,
} from "./filters";
import { type CellFilesState, legendView } from "./legendView";
import { MapPanel } from "./MapPanel";
import "./map.css";
import {
  isPhone,
  phoneControls,
  phoneRestShare,
  phoneSheet,
  phoneTop,
  revealShift,
} from "./phone";
import { type Place, placeAttribution } from "./places";
import { StationChoice } from "./StationChoice";
import { StationSheet } from "./StationSheet";
import {
  isStationId,
  type MapStation,
  operatorColors,
  type Station,
  stationsAt,
  toMapData,
  toStations,
} from "./stations";

// Switzerland, with a margin for the stations near the border.
const switzerland: [[number, number], [number, number]] = [
  [5.8, 45.75],
  [10.6, 47.85],
];

// The zoom at which the map shows a station found by its label or named in
// the address.
const stationZoom = 15;

// The zoom at which the map shows an address found by the search, and the
// largest at which it fits a postcode or a municipality.
const addressZoom = 17;
const areaMaxZoom = 15;

// The room the panel takes at the left of a large screen: its width and
// margins.
const panelWidth = 408;

// How far from the middle of the map a station must be drawn to be seen
// beside the panel, in pixels: on a phone, between the filters and its sheet.
function besidePanel(): [number, number] {
  return isPhone() ? [0, (phoneTop - phoneSheet) / 2] : [panelWidth / 2, 0];
}

// On a phone, moves the map when a sheet of that height covers a station, or
// the controls do, which stand above a sheet at rest.
function reveal(
  map: MapLibreMap,
  coordinates: [number, number],
  sheet: number,
  atRest: boolean,
) {
  if (!isPhone()) {
    return;
  }
  const { clientWidth, clientHeight } = map.getContainer();
  const { x, y } = map.project(coordinates);
  const controls =
    atRest && x > clientWidth - phoneControls.width ? phoneControls.height : 0;
  const shift = revealShift(y, clientHeight, sheet + controls);
  if (shift !== 0) {
    map.panBy([0, shift]);
  }
}

// Rewrites the parameters of the page's address without reloading it, and
// keeps the map's position, which MapLibre writes after `#map=`. Commas stay
// as they are, so that a shared address reads `operator=swisscom,salt`.
function updateAddress(change: (search: URLSearchParams) => void) {
  const url = new URL(window.location.href);
  const search = new URLSearchParams(url.search);
  change(search);
  url.search = search.toString().replaceAll("%2C", ",");
  window.history.replaceState(window.history.state, "", url);
}

const operatorColor: ExpressionSpecification = [
  "match",
  ["get", "operator"],
  ...Object.entries(operatorColors).flat(),
  operatorColors.other,
] as unknown as ExpressionSpecification;

// What the map draws in colours of its own rather than an operator's, in
// each theme: the groups of stations stand out dark on the light base map and
// light on the dark one, as do the outline of the open stations and the
// address found by the search.
const overlayColors: Record<
  Theme,
  {
    cluster: string;
    outline: string;
    count: string;
    selected: string;
    place: string;
    placeHalo: string;
  }
> = {
  light: {
    cluster: "#16181c",
    outline: "#ffffff",
    count: "#ffffff",
    selected: "#16181c",
    place: "#0f172a",
    placeHalo: "rgba(15, 23, 42, 0.18)",
  },
  dark: {
    cluster: "#eceef1",
    outline: "#0f1115",
    count: "#16181c",
    selected: "#ffffff",
    place: "#eceef1",
    placeHalo: "rgba(236, 238, 241, 0.18)",
  },
};

// Cells no station of the public file has, drawn hollow.
const noStation: ExpressionSpecification = ["has", "noStation"];

function overlayPaint(theme: Theme) {
  const colors = overlayColors[theme];
  const cellColor: ExpressionSpecification = [
    "case",
    noStation,
    hollowColors[theme],
    positionColor,
  ];
  return {
    clusters: {
      "circle-color": colors.cluster,
      "circle-stroke-color": colors.outline,
    },
    "cluster-counts": { "text-color": colors.count },
    selected: { "circle-stroke-color": colors.selected },
    "cell-positions": { "circle-color": cellColor },
    "cell-dots": { "circle-color": cellColor },
    "place-halo": {
      "circle-color": colors.placeHalo,
      "circle-stroke-color": colors.place,
    },
    place: {
      "circle-color": colors.place,
      "circle-stroke-color": colors.outline,
    },
  };
}

// Gives the map's own layers their colours in another theme.
function restyleOverlay(theme: Theme) {
  const paint: Record<string, object> = overlayPaint(theme);
  return (layer: LayerSpecification): LayerSpecification => {
    const own = paint[layer.id];
    return own && "paint" in layer
      ? ({ ...layer, paint: { ...layer.paint, ...own } } as LayerSpecification)
      : layer;
  };
}

interface Props {
  locale: Locale;
  // The origin of the public API, which the browser calls itself.
  apiUrl: string;
}

// `baseMapError`: the stations are drawn, the background is missing.
type Status = "loading" | "ready" | "error" | "baseMapError";

export default function StationMap({ locale, apiUrl }: Props) {
  const container = useRef<HTMLElement>(null);
  const map = useRef<MapLibreMap | null>(null);
  const [status, setStatus] = useState<Status>("loading");
  // The stations under the last click: one opens its sheet, several are
  // listed to choose from.
  const [selected, setSelected] = useState<MapStation[]>([]);
  // The list a sheet was chosen from, to go back to it.
  const [choice, setChoice] = useState<MapStation[]>([]);
  // Every station of the latest snapshot, once loaded, and what the visitor
  // chose to see, read first from the address so that a view can be shared.
  const [stations, setStations] = useState<Station[]>([]);
  const [filters, setFilters] = useState<Filters>(() =>
    readFilters(new URLSearchParams(window.location.search)),
  );
  // The station and the position the address names, read once, before this
  // component and MapLibre rewrite the address.
  const [namedStation] = useState(() =>
    new URLSearchParams(window.location.search).get("station"),
  );
  const [namedPosition] = useState(() => hasMapPosition(window.location.hash));
  // Whether the station the address names was opened, or found missing: the
  // address keeps it until then.
  const [restored, setRestored] = useState(false);
  const [sourceReady, setSourceReady] = useState(false);
  // The cells: which files are in, whether a tile failed, and the zoom, which
  // decides what the map draws of them.
  const [cellFiles, setCellFiles] = useState<CellFilesState>({
    type: "loading",
  });
  const [tilesFailed, setTilesFailed] = useState(false);
  const [cellLayersReady, setCellLayersReady] = useState(false);
  const [zoom, setZoom] = useState(0);
  const [direction, setDirection] = useState<
    { station: string; key: string } | undefined
  >(undefined);
  // Groups the cells in view into directions again: set once the map is
  // made, and read with the filters of the moment.
  const refreshDirections = useRef<() => void>(() => {});
  // The theme the map is drawn in, which the base map's style decides: it
  // lags the page's while the next style loads, and stays when it fails.
  const drawnTheme = useRef<Theme>(currentTheme());
  // Each station's point, from which its directions are drawn.
  const stationPoints = useRef(new Map<string, [number, number]>());
  // The stations the filters keep, and the cells they keep: those of the
  // stations shown, so that a station's sectors hide with its point. Until
  // the stations are known, a filter hides every cell of a station.
  const { shown, cells, directions } = useMemo(() => {
    const shown = stations.filter((station) => matches(station, filters));
    const ids = shown.map((station) => station.id);
    return {
      shown,
      cells: cellFilter(filters, ids),
      directions: {
        filter: cellFilter(filters),
        shown: isEveryStationShown(filters) ? undefined : new Set(ids),
      },
    };
  }, [stations, filters]);
  const directionsRef = useRef(directions);
  directionsRef.current = directions;
  const t = translator(locale);

  useEffect(() => {
    const element = container.current;
    if (element === null) {
      return;
    }
    let cancelled = false;
    let instance: MapLibreMap | undefined;

    // The stations load while the base map does.
    const api = createApiClient(apiUrl, browserTimeoutMs);
    const stations = api.GET("/v1/stations").then(({ data, response }) => {
      if (data === undefined) {
        throw new Error(`The API answered ${response.status}`);
      }
      return toStations(data);
    });
    stations.catch((cause: unknown) => {
      console.error("Loading the stations failed:", cause);
      if (!cancelled) {
        setStatus("error");
      }
    });
    // Which operators have a file, and of which day: without it, the map
    // cannot say whose cells are missing, and draws none (the rule for the
    // cells, docs/roadmap.md). The first page holds them.
    api
      .GET("/v1/cells/files", { params: { query: { limit: 1 } } })
      .then(({ data, response }) => {
        if (data === undefined) {
          throw new Error(`The API answered ${response.status}`);
        }
        if (!cancelled) {
          setCellFiles({ type: "ready", latest: data.latestFiles });
        }
      })
      .catch((cause: unknown) => {
        console.error("Loading the antenna files failed:", cause);
        if (!cancelled) {
          setCellFiles({ type: "error" });
        }
      });

    // The base map follows the site's theme, even when it changes while the
    // page is open: the stations, the cells and the view stay. A change
    // before the map has loaded is made once it has. `theme` is the one
    // asked for, `drawnTheme` the one drawn: the sectors change with the base
    // map, once its style has loaded, and not when it fails.
    let theme = currentTheme();
    drawnTheme.current = theme;
    let loaded = false;
    const changeTheme = () => {
      const current = instance;
      if (!current || !loaded) {
        return;
      }
      const next = theme;
      switchBaseMap(current, next, locale, restyleOverlay(next)).then(
        (switched) => {
          if (!switched || cancelled) {
            return;
          }
          drawnTheme.current = next;
          for (const { name, image } of sectorImages(next)) {
            if (current.hasImage(name)) {
              current.updateImage(name, image);
            }
          }
        },
      );
    };
    const stopWatching = onThemeChange((next) => {
      theme = next;
      changeTheme();
    });

    // When the base map's style fails, the map is drawn on a plain
    // background and the stations stay on screen.
    loadBaseMap(theme, locale).then(({ style, failed }) => {
      if (!cancelled) {
        instance = start(style, failed);
      }
    });

    function start(
      style: StyleSpecification,
      styleFailed: boolean,
    ): MapLibreMap | undefined {
      let instance: MapLibreMap;
      try {
        instance = new MapLibreMap({
          container: element as HTMLElement,
          style,
          bounds: switzerland,
          maxBounds: [
            [3.5, 44.5],
            [13, 49],
          ],
          // The position goes into the address, after `#map=`, so that a
          // view can be shared.
          hash: "map",
          attributionControl: false,
          dragRotate: false,
          pitchWithRotate: false,
          // A flat map: a click is measured against a sector as drawn flat.
          maxPitch: 0,
        });
      } catch (cause) {
        // Most often a browser without WebGL.
        console.error("Creating the map failed:", cause);
        setStatus("error");
        return undefined;
      }
      map.current = instance;
      let baseMapFailed = styleFailed;
      if (styleFailed) {
        setStatus((current) =>
          current === "error" ? current : "baseMapError",
        );
      }

      instance.touchZoomRotate.disableRotation();
      // Behind a button only on a small map: OpenMapTiles asks for a visible
      // credit where it fits. There MapLibre shows them unfolded; they fold
      // at the first pan, zoom or click (MapLibre folds them on a drag), or
      // after five seconds, as OpenStreetMap's attribution guidelines allow:
      // unfolded, they cover the bottom of the map. The button unfolds them
      // again. swisstopo's credit, for the search by address, is there from
      // the start.
      instance.addControl(
        new AttributionControl({
          customAttribution: [mapCredits(locale).stations, placeAttribution],
        }),
      );
      if (element) {
        const mapElement = element;
        instance.on("movestart", (event) => {
          // Only the visitor's moves: not the map placed from the address.
          if (event.originalEvent) {
            foldCredits(mapElement);
          }
        });
        instance.on("click", () => foldCredits(mapElement));
        // The five seconds count once the base map's credit is in.
        let cancelFold = () => {};
        instance.once("load", () => {
          cancelFold = foldCreditsSoon(mapElement);
        });
        instance.once("remove", () => cancelFold());
      }
      // The credits grow with the cells' and wrap on a narrow map: what stands
      // at the bottom of the map stays above them.
      const credits = element?.querySelector<HTMLElement>(
        ".maplibregl-ctrl-bottom-right",
      );
      if (credits && typeof ResizeObserver !== "undefined") {
        const observer = new ResizeObserver(() => {
          // On the map's wrapper, which holds the pill and the legend too.
          element?.parentElement?.style.setProperty(
            "--attribution-height",
            `${credits.offsetHeight}px`,
          );
        });
        observer.observe(credits);
        instance.once("remove", () => observer.disconnect());
      }
      instance.addControl(
        new NavigationControl({ showCompass: false }),
        "top-right",
      );
      // The visitor's position, only when they ask for it.
      instance.addControl(
        new GeolocateControl({
          positionOptions: { enableHighAccuracy: true },
          trackUserLocation: false,
        }),
        "top-right",
      );

      // One tile that fails leaves a hole. Before the map has loaded, any other
      // error means the base map cannot be drawn: its tile source, its fonts or
      // its sprites failed. The stations are still drawn, but the error stays
      // shown.
      instance.on("error", (event) => {
        // A tile of the cells that fails leaves a hole the legend tells of
        // until the page is loaded again: MapLibre does not ask for a failed
        // tile again. The stations stay.
        if ("sourceId" in event && event.sourceId === "cells") {
          if (!cancelled) {
            setTilesFailed(true);
          }
          console.error("Loading a tile of the cells failed:", event.error);
          return;
        }
        if (!loaded && !("tile" in event) && !cancelled) {
          baseMapFailed = true;
          console.error("Loading the base map failed:", event.error);
          setStatus((current) =>
            current === "error" ? current : "baseMapError",
          );
          return;
        }
        console.error(event.error);
      });

      instance.on("load", async () => {
        loaded = true;
        const paint = overlayPaint(drawnTheme.current);
        addCellLayers(instance);
        instance.addSource("stations", {
          type: "geojson",
          data: { type: "FeatureCollection", features: [] },
          cluster: true,
          clusterMaxZoom,
          clusterRadius: 50,
        });
        instance.addLayer({
          id: "clusters",
          type: "circle",
          source: "stations",
          filter: ["has", "point_count"],
          paint: {
            ...paint.clusters,
            "circle-opacity": 0.85,
            "circle-radius": [
              "step",
              ["get", "point_count"],
              14,
              50,
              18,
              250,
              23,
              1000,
              29,
            ],
            "circle-stroke-width": 2,
          },
        });
        // The counts are written with the base map's fonts, which the plain
        // background does not have.
        if (instance.getStyle().glyphs) {
          instance.addLayer({
            id: "cluster-counts",
            type: "symbol",
            source: "stations",
            filter: ["has", "point_count"],
            layout: {
              "text-field": ["get", "point_count_abbreviated"],
              "text-font": ["Noto Sans Bold"],
              "text-size": 12,
              "text-allow-overlap": true,
            },
            paint: paint["cluster-counts"],
          });
        }
        instance.addLayer({
          id: "stations",
          type: "circle",
          source: "stations",
          filter: ["!", ["has", "point_count"]],
          paint: {
            "circle-color": operatorColor,
            // Small while the sectors are short, so that a station's point
            // leaves its sectors to be seen (src/map/directions.ts).
            "circle-radius": [
              "interpolate",
              ["linear"],
              ["zoom"],
              8,
              4,
              14,
              4.5,
              17,
              9,
            ],
            "circle-stroke-color": "#ffffff",
            "circle-stroke-width": [
              "interpolate",
              ["linear"],
              ["zoom"],
              8,
              1,
              14,
              1.5,
              17,
              2.5,
            ],
          },
        });
        instance.addLayer({
          id: "selected",
          type: "circle",
          source: "stations",
          filter: ["in", ["get", "id"], ["literal", []]],
          paint: {
            "circle-color": "rgba(0, 0, 0, 0)",
            // Close around the point while the sectors are short, so as
            // not to hide the open station's own.
            "circle-radius": [
              "interpolate",
              ["linear"],
              ["zoom"],
              8,
              6.5,
              14,
              6.5,
              17,
              13,
            ],
            ...paint.selected,
            "circle-stroke-width": [
              "interpolate",
              ["linear"],
              ["zoom"],
              14,
              2,
              17,
              3.5,
            ],
          },
        });
        if (theme !== drawnTheme.current) {
          changeTheme();
        }

        try {
          const data = await stations;
          if (!cancelled) {
            stationPoints.current = new Map(
              data.map((station) => [station.id, station.coordinates]),
            );
            refreshDirections.current();
            setStations(data);
            setSourceReady(true);
            setStatus(baseMapFailed ? "baseMapError" : "ready");
          }
        } catch {
          // Already reported when the request failed.
        }
      });

      setZoom(instance.getZoom());
      instance.on("zoomend", () => {
        if (!cancelled) {
          setZoom(instance.getZoom());
        }
      });

      instance.on("click", "clusters", async (event) => {
        const feature = event.features?.[0];
        const clusterId = feature?.properties?.cluster_id;
        if (
          feature?.geometry.type !== "Point" ||
          typeof clusterId !== "number"
        ) {
          return;
        }
        try {
          const zoom = await instance
            .getSource<GeoJSONSource>("stations")
            ?.getClusterExpansionZoom(clusterId);
          if (!cancelled) {
            instance.easeTo({
              center: feature.geometry.coordinates as [number, number],
              zoom: Math.min(
                zoom ?? instance.getZoom() + 2,
                clusterMaxZoom + 1,
              ),
            });
          }
        } catch {
          // The stations changed while the cluster was being read: no zoom.
        }
      });
      instance.on("click", "stations", (event) => {
        const found = stationsAt(event.features ?? []);
        if (found.length > 0) {
          setChoice([]);
          setSelected(found);
          const geometry = event.features?.[0]?.geometry;
          if (geometry?.type === "Point") {
            reveal(
              instance,
              geometry.coordinates as [number, number],
              found.length > 1
                ? window.innerHeight * phoneRestShare
                : phoneSheet,
              true,
            );
          }
        }
      });
      for (const layer of ["clusters", "stations"]) {
        instance.on("mouseenter", layer, () => {
          instance.getCanvas().style.cursor = "pointer";
        });
        instance.on("mouseleave", layer, () => {
          instance.getCanvas().style.cursor = "";
        });
      }

      // A sector of a station opens its sheet on that direction. A station's
      // point, drawn over the sectors, takes the click first. MapLibre finds
      // an icon by its square: the click is measured against the sector's
      // shape, and the topmost sector that holds it wins.
      const sectorAt = (point: { x: number; y: number }) => {
        if (
          !instance.getLayer("cell-sectors") ||
          instance.getZoom() < cellZoom ||
          instance.queryRenderedFeatures([point.x, point.y], {
            layers: ["stations", "clusters"],
          }).length > 0
        ) {
          return undefined;
        }
        const radius = sectorRadiusAt(instance.getZoom());
        const found = instance.queryRenderedFeatures(
          [
            [point.x - radius, point.y - radius],
            [point.x + radius, point.y + radius],
          ],
          { layers: ["cell-sectors"] },
        );
        for (const feature of found) {
          const { stationId, operator, azimuth } = feature.properties;
          if (
            feature.geometry.type !== "Point" ||
            typeof stationId !== "string" ||
            typeof azimuth !== "number"
          ) {
            continue;
          }
          const apex = instance.project(
            feature.geometry.coordinates as [number, number],
          );
          // On the screen, the azimuth turns with the map.
          const turned = azimuth - instance.getBearing();
          if (inSector(point.x - apex.x, point.y - apex.y, turned, radius)) {
            return {
              station: {
                id: stationId,
                name: "",
                operator: (Object.hasOwn(operatorColors, operator)
                  ? operator
                  : "other") as MapStation["operator"],
              },
              direction: String(azimuth),
              coordinates: feature.geometry.coordinates as [number, number],
            };
          }
        }
        return undefined;
      };
      instance.on("click", (event) => {
        const hit = sectorAt(event.point);
        if (hit) {
          setChoice([]);
          setSelected([hit.station]);
          setDirection({ station: hit.station.id, key: hit.direction });
          reveal(instance, hit.coordinates, phoneSheet, true);
        }
      });
      instance.on("mousemove", (event) => {
        // Before the map has loaded, its layers do not exist yet.
        if (!instance.getLayer("cell-sectors")) {
          return;
        }
        const canvas = instance.getCanvas();
        if (sectorAt(event.point)) {
          canvas.style.cursor = "pointer";
        } else if (
          instance.queryRenderedFeatures([event.point.x, event.point.y], {
            layers: ["stations", "clusters"],
          }).length === 0
        ) {
          canvas.style.cursor = "";
        }
      });

      return instance;
    }

    // The cells' tiles and how they are drawn, under the stations, hidden
    // until the files are known, and neither loaded nor drawn while the
    // stations are grouped. Their credit joins the map's attribution while
    // they are drawn.
    function addCellLayers(instance: MapLibreMap) {
      const paint = overlayPaint(drawnTheme.current);
      for (const { name, image } of sectorImages(drawnTheme.current)) {
        instance.addImage(name, image, { pixelRatio: sectorPixelRatio });
      }
      instance.addSource("cells", {
        type: "vector",
        tiles: [tileUrl(apiUrl)],
        minzoom: tileMinZoom,
        maxzoom: tileMaxZoom,
        bounds: tileBounds,
        attribution: mapCredits(locale).cells,
      });
      // Below zoom 12: a circle per place, in its operator's colour, the
      // larger the more cells; hollow when no station of the public file has
      // them.
      instance.addLayer({
        id: "cell-positions",
        type: "circle",
        source: "cells",
        "source-layer": "positions",
        minzoom: tileMinZoom,
        maxzoom: cellZoom,
        layout: { visibility: "none" },
        paint: {
          ...paint["cell-positions"],
          "circle-opacity": ["case", noStation, 0.9, 0.22],
          "circle-radius": [
            "interpolate",
            ["linear"],
            ["zoom"],
            tileMinZoom,
            ["min", 12, ["+", 2, ["*", 0.9, ["sqrt", ["get", "cells"]]]]],
            cellZoom,
            ["min", 22, ["+", 4, ["*", 1.8, ["sqrt", ["get", "cells"]]]]],
          ],
          "circle-stroke-color": positionColor,
          "circle-stroke-opacity": ["case", noStation, 1, 0.55],
          "circle-stroke-width": [
            "interpolate",
            ["linear"],
            ["zoom"],
            tileMinZoom,
            ["case", noStation, 1.5, 0.75],
            cellZoom,
            ["case", noStation, 2, 1],
          ],
        },
      });
      // From zoom 12: a sector per direction of a station, in its
      // operator's colour, grouped in the browser from the cells the tiles
      // hold (src/map/directions.ts); hollow when no station has them.
      instance.addSource("directions", {
        type: "geojson",
        data: { type: "FeatureCollection", features: [] },
      });
      instance.addLayer({
        id: "cell-sectors",
        type: "symbol",
        source: "directions",
        minzoom: cellZoom,
        layout: {
          "icon-image": [
            "concat",
            "sector-",
            [
              "match",
              ["get", "operator"],
              Object.keys(operatorColors),
              ["get", "operator"],
              "other",
            ],
            ["case", noStation, "-hollow", ""],
          ],
          "icon-rotate": ["get", "azimuth"],
          "icon-rotation-alignment": "map",
          "icon-allow-overlap": true,
          "icon-ignore-placement": true,
          "icon-size": sectorSize(),
        },
        paint: { "icon-opacity": 1 },
      });
      // A cell without an azimuth: a dot in its operator's colour.
      instance.addLayer({
        id: "cell-dots",
        type: "circle",
        source: "cells",
        "source-layer": "cells",
        minzoom: cellZoom,
        filter: ["!", ["has", "azimuth"]],
        layout: { visibility: "none" },
        paint: {
          ...paint["cell-dots"],
          "circle-radius": [
            "interpolate",
            ["linear"],
            ["zoom"],
            12,
            2.5,
            16,
            5,
          ],
          "circle-stroke-color": ["case", noStation, positionColor, "#ffffff"],
          "circle-stroke-width": ["case", noStation, 1.5, 1],
        },
      });
      // The directions are grouped again once a tile of cells arrives, the
      // map has moved, or the filters change; at most once a frame.
      let frame = 0;
      let empty = true;
      const regroup = () => {
        const source = instance.getSource<GeoJSONSource>("directions");
        if (!source) {
          return;
        }
        const shown =
          instance.getLayoutProperty("cell-dots", "visibility") === "visible";
        if (!shown || instance.getZoom() < cellZoom) {
          if (!empty) {
            source.setData({ type: "FeatureCollection", features: [] });
            empty = true;
          }
          return;
        }
        const { filter, shown: stationsShown } = directionsRef.current;
        const cells = instance
          .querySourceFeatures("cells", {
            sourceLayer: "cells",
            filter: ["all", ["has", "azimuth"], filter],
          })
          .filter((cell) => keepsStation(cell.properties, stationsShown));
        source.setData(
          groupDirections(cells, (id) => stationPoints.current.get(id)),
        );
        empty = false;
      };
      const refresh = () => {
        cancelAnimationFrame(frame);
        frame = requestAnimationFrame(regroup);
      };
      instance.on("sourcedata", (event) => {
        if (event.sourceId === "cells") {
          refresh();
        }
      });
      instance.on("moveend", refresh);
      instance.once("remove", () => cancelAnimationFrame(frame));
      refreshDirections.current = refresh;
      setCellLayersReady(true);
    }

    return () => {
      cancelled = true;
      stopWatching();
      map.current = null;
      setCellLayersReady(false);
      instance?.remove();
    };
  }, [apiUrl, locale]);

  const [only] = selected;
  const openId = selected.length === 1 ? only?.id : undefined;
  // The direction chosen on the open station's sheet or on the map; it ends
  // with that sheet, so that the station opens on all its cells next time.
  const chosenDirection =
    direction?.station === openId ? direction?.key : undefined;
  useEffect(() => {
    setDirection((current) =>
      current?.station === openId ? current : undefined,
    );
  }, [openId]);
  const chooseDirection = useCallback(
    (key: string | undefined) =>
      setDirection(
        key === undefined || openId === undefined
          ? undefined
          : { station: openId, key },
      ),
    [openId],
  );

  // Outline the stations whose sheet or list is open.
  useEffect(() => {
    const instance = map.current;
    if (instance?.getLayer("selected")) {
      instance.setFilter("selected", [
        "in",
        ["get", "id"],
        ["literal", selected.map((station) => station.id)],
      ]);
    }
  }, [selected]);

  // Draw the stations the filters keep.
  useEffect(() => {
    if (sourceReady) {
      map.current
        ?.getSource<GeoJSONSource>("stations")
        ?.setData(toMapData(shown));
    }
  }, [shown, sourceReady]);

  // Draw the cells once the files are known, with the filters: the
  // operators, the technologies and the bands, and the stations shown.
  useEffect(() => {
    const instance = map.current;
    if (!cellLayersReady || !instance) {
      return;
    }
    const visibility = cellFiles.type === "ready" ? "visible" : "none";
    const layers: [string, FilterSpecification][] = [
      ["cell-positions", positionFilter(filters)],
      ["cell-dots", ["all", ["!", ["has", "azimuth"]], cells]],
    ];
    for (const [id, filter] of layers) {
      if (!instance.getLayer(id)) {
        continue;
      }
      instance.setLayoutProperty(id, "visibility", visibility);
      instance.setFilter(id, filter);
    }
    refreshDirections.current();
  }, [cellLayersReady, cellFiles, filters, cells]);

  // The sectors of the station whose sheet is open stay vivid, on top; the
  // others fade, so that one operator's directions read apart from the
  // others' at the same place.
  useEffect(() => {
    const instance = map.current;
    if (!cellLayersReady || !instance?.getLayer("cell-sectors")) {
      return;
    }
    // The open station's sectors, and among them the chosen direction's.
    let opacity: ExpressionSpecification | number = 1;
    let order: ExpressionSpecification | undefined;
    let station: ExpressionSpecification | undefined;
    if (openId !== undefined) {
      station = ["==", ["get", "stationId"], openId];
      opacity = ["case", station, 1, 0.2];
      order = ["case", station, 1, 0];
      if (chosenDirection !== undefined) {
        const pointing: ExpressionSpecification = [
          "all",
          station,
          ["==", ["to-string", ["get", "azimuth"]], chosenDirection],
        ];
        opacity = ["case", pointing, 1, station, 0.4, 0.15];
        order = ["case", pointing, 2, station, 1, 0];
      }
    }
    instance.setPaintProperty("cell-sectors", "icon-opacity", opacity);
    instance.setLayoutProperty("cell-sectors", "symbol-sort-key", order);
    const dots: ExpressionSpecification | number = station
      ? ["case", station, 1, 0.2]
      : 1;
    instance.setPaintProperty("cell-dots", "circle-opacity", dots);
    instance.setPaintProperty("cell-dots", "circle-stroke-opacity", dots);
  }, [cellLayersReady, openId, chosenDirection]);

  // Keep the filters in the address.
  useEffect(() => {
    updateAddress((search) => writeFilters(filters, search));
  }, [filters]);

  // Keep the station whose sheet is open in the address, once the one it
  // named is restored.
  useEffect(() => {
    if (!restored) {
      return;
    }
    updateAddress((search) => {
      if (openId === undefined) {
        search.delete("station");
      } else {
        search.set("station", openId);
      }
    });
  }, [openId, restored]);

  // Open the station the address names, once the stations are loaded, and
  // show it unless the address also gives the map's position.
  const opened = useRef(false);
  useEffect(() => {
    if (opened.current || stations.length === 0) {
      return;
    }
    opened.current = true;
    setRestored(true);
    const id = namedStation;
    if (id === null || !isStationId(id)) {
      return;
    }
    const station = stations.find((candidate) => candidate.id === id);
    // A station no longer published still has a sheet, read from the API.
    setSelected([station ?? { id, name: "", operator: "other" }]);
    if (station) {
      setFilters((current) => including(current, station));
      if (!namedPosition) {
        map.current?.easeTo({
          center: station.coordinates,
          zoom: stationZoom,
          offset: besidePanel(),
          duration: 0,
        });
      }
    }
  }, [stations, namedStation, namedPosition]);

  // A station found by its label: show it, even if the filters hid it, and
  // open its sheet.
  const find = useCallback((station: Station) => {
    setFilters((current) => including(current, station));
    map.current?.flyTo({
      center: station.coordinates,
      zoom: stationZoom,
      offset: besidePanel(),
    });
    setChoice([]);
    setSelected([station]);
  }, []);

  // A place found by the search: show it, and mark an address with a point.
  const showPlace = useCallback((place: Place) => {
    const instance = map.current;
    if (!instance) {
      return;
    }
    // The place takes the panel: the open station closes.
    setChoice([]);
    setSelected([]);
    const data = {
      type: "FeatureCollection" as const,
      features:
        place.origin === "address"
          ? [
              {
                type: "Feature" as const,
                geometry: { type: "Point" as const, coordinates: place.center },
                properties: {},
              },
            ]
          : [],
    };
    const source = instance.getSource<GeoJSONSource>("place");
    if (source) {
      source.setData(data);
    } else {
      instance.addSource("place", { type: "geojson", data });
      // A halo around a dot, unlike the stations' coloured points, in the
      // colours of the theme the map is drawn in.
      const paint = overlayPaint(drawnTheme.current);
      instance.addLayer({
        id: "place-halo",
        type: "circle",
        source: "place",
        paint: {
          ...paint["place-halo"],
          "circle-radius": 18,
          "circle-stroke-width": 1,
        },
      });
      instance.addLayer({
        id: "place",
        type: "circle",
        source: "place",
        paint: {
          ...paint.place,
          "circle-radius": 5,
          "circle-stroke-width": 2,
        },
      });
    }
    // The place is framed beside the panel: at its right on a large screen,
    // under the search and the filters on a phone.
    const padding = isPhone()
      ? { top: phoneTop + 24, bottom: 48, left: 24, right: 24 }
      : { top: 80, bottom: 48, left: panelWidth + 48, right: 80 };
    // The padding frames this view only: given to `flyTo`, it would stay
    // for every later move.
    const zoom = place.origin === "address" ? addressZoom : areaMaxZoom;
    const camera = instance.cameraForBounds(
      place.bounds ?? [place.center, place.center],
      { padding, maxZoom: zoom },
    );
    instance.flyTo(camera ?? { center: place.center, zoom });
  }, []);

  const clearPlace = useCallback(() => {
    map.current
      ?.getSource<GeoJSONSource>("place")
      ?.setData({ type: "FeatureCollection", features: [] });
  }, []);

  const close = useCallback(() => {
    setChoice([]);
    setSelected([]);
  }, []);

  // The sheet pulled up: the open station stays in sight, with the direction
  // chosen on its rose. A flight to a station found ends first.
  const revealOpen = useCallback(
    (sheet: number) => {
      const instance = map.current;
      const point =
        openId === undefined ? undefined : stationPoints.current.get(openId);
      if (!instance || !point) {
        return undefined;
      }
      const show = () => reveal(instance, point, sheet, false);
      if (!instance.isMoving()) {
        show();
        return undefined;
      }
      instance.once("moveend", show);
      return () => {
        instance.off("moveend", show);
      };
    },
    [openId],
  );

  const filtered = !isEveryStationShown(filters);
  const detailKey =
    selected.map((station) => station.id).join(" ") || undefined;
  const detail =
    selected.length === 1 && only ? (
      <StationSheet
        key={only.id}
        direction={chosenDirection}
        onDirection={chooseDirection}
        id={only.id}
        locale={locale}
        apiUrl={apiUrl}
        onClose={close}
        back={
          choice.length > 1
            ? {
                label: t("choice.title", {
                  count: formatNumber(locale, choice.length),
                }),
                onBack: () => {
                  setSelected(choice);
                  setChoice([]);
                },
              }
            : undefined
        }
      />
    ) : selected.length > 1 ? (
      <StationChoice
        stations={selected}
        locale={locale}
        onChoose={(station) => {
          setChoice(selected);
          setSelected([station]);
        }}
        onClose={close}
      />
    ) : null;

  return (
    <div className="station-map absolute inset-0">
      {/* `absolute!`: MapLibre's own stylesheet, outside Tailwind's layers,
          makes its container `position: relative`, and would win otherwise. */}
      <section
        ref={container}
        className="absolute! inset-0"
        aria-label={t("map.label")}
      />
      {/* The search shows once the map can move to what it finds. */}
      {sourceReady && (
        <MapPanel
          locale={locale}
          stations={stations}
          onFind={find}
          onPlace={showPlace}
          onClearPlace={clearPlace}
          detail={detail}
          onExpand={revealOpen}
          detailKey={detailKey}
        />
      )}
      {/* The count of the stations stands at the bottom of a large screen,
          and under the filters on a phone, where it leaves its room to an
          open station. */}
      {(status !== "ready" || filtered) && (
        <div
          className={`${selected.length > 0 && status === "ready" ? "phone:hidden" : ""} absolute bottom-[calc(var(--attribution-height,0px)+0.75rem)] left-[calc(50%+12.75rem)] z-[2] flex max-w-[calc(100%-27rem)] -translate-x-1/2 flex-wrap items-center justify-center gap-x-1 rounded-[1.5rem] bg-surface py-1 pr-1 pl-4 text-[0.875rem] font-semibold shadow-float phone:inset-x-3 phone:text-[0.8125rem] phone:top-[7.75rem] phone:bottom-auto phone:mx-auto phone:w-fit phone:max-w-full phone:translate-x-0`}
        >
          {status !== "ready" ? (
            <p
              className={`py-1.5 pr-3 ${status === "loading" ? "text-foreground" : "text-danger"}`}
              role="status"
            >
              {
                {
                  loading: t("map.loading"),
                  error: t("map.error"),
                  baseMapError: t("map.baseMapError"),
                }[status]
              }
            </p>
          ) : (
            <>
              <p role="status" className="py-1.5 text-center">
                {t("filters.count", {
                  shown: formatNumber(locale, shown.length),
                  total: formatNumber(locale, stations.length),
                })}
              </p>
              <button
                type="button"
                className="min-h-9 cursor-pointer rounded-full bg-field px-3 font-bold whitespace-nowrap text-accent"
                onClick={() => setFilters(allFilters())}
              >
                <span className="phone:hidden">{t("filters.reset")}</span>
                <span className="hidden phone:inline">
                  {t("filters.everything")}
                </span>
              </button>
            </>
          )}
        </div>
      )}
      {cellLayersReady && (
        <CellsLegend
          locale={locale}
          view={legendView(locale, cellFiles, tilesFailed, zoom, filters)}
          detailKey={detailKey}
        />
      )}
      {/* After the legend, at the same level: their menus open over it. */}
      {stations.length > 0 && (
        <FilterChips locale={locale} filters={filters} onFilters={setFilters} />
      )}
    </div>
  );
}
