import {
  AttributionControl,
  type ExpressionSpecification,
  type GeoJSONSource,
  GeolocateControl,
  type LayerSpecification,
  Map as MapLibreMap,
  NavigationControl,
  type SymbolLayerSpecification,
} from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";
import { useEffect, useRef, useState } from "react";
import type { Locale } from "../i18n/locales";
import { translator } from "../i18n/translate";
import { currentTheme, onThemeChange, type Theme } from "../theme";
import { loadBaseMap, mapLimits, switchBaseMap, switzerland } from "./basemap";
import {
  type ChangedSite,
  type ChangeGroup,
  changeGroups,
  changeSymbols,
  type View,
} from "./changes";
import { foldCreditsSoon, mapCredits } from "./credits";
import "./map.css";

interface Props {
  locale: Locale;
  // The sites the filters keep.
  sites: ChangedSite[];
  chosen: ChangedSite[];
  // The site to zoom in on.
  target: ChangedSite | undefined;
  onChoose: (ids: string[]) => void;
  onView: (view: View) => void;
}

// The zoom at which the map shows one site, unless it is closer already.
const siteZoom = 15;

// The size of a symbol on the screen, in pixels, and how much finer its image
// is.
const symbolSize = 24;
const symbolRatio = 3;

// The rarest news on top: a correction never hides a site that appeared.
const drawnLast: Record<ChangeGroup, number> = {
  moved: 0,
  changed: 1,
  disappeared: 2,
  appeared: 3,
};

// The outline of the sites chosen, against each base map.
const outline: Record<Theme, string> = { light: "#16181c", dark: "#ffffff" };

function restyle(theme: Theme) {
  return (layer: LayerSpecification): LayerSpecification =>
    layer.id === "chosen" && layer.type === "circle"
      ? {
          ...layer,
          paint: { ...layer.paint, "circle-stroke-color": outline[theme] },
        }
      : layer;
}

// A group's symbol as an image of the map: its disc, ringed in white, and its
// shape, as `ChangeSymbol` draws them.
function symbolImage(group: ChangeGroup): ImageData | undefined {
  const canvas = document.createElement("canvas");
  canvas.width = symbolSize * symbolRatio;
  canvas.height = symbolSize * symbolRatio;
  const context = canvas.getContext("2d");
  if (!context) {
    return undefined;
  }
  const { color, path } = changeSymbols[group];
  context.scale(symbolRatio, symbolRatio);
  context.beginPath();
  context.arc(12, 12, 10.75, 0, 2 * Math.PI);
  context.fillStyle = color;
  context.fill();
  context.strokeStyle = "#ffffff";
  context.lineWidth = 1.5;
  context.stroke();
  context.lineWidth = 2.6;
  context.lineCap = "round";
  context.lineJoin = "round";
  context.stroke(new Path2D(path));
  return context.getImageData(0, 0, canvas.width, canvas.height);
}

function toMapData(sites: ChangedSite[]) {
  return {
    type: "FeatureCollection" as const,
    features: sites.map(({ id, group, coordinates }) => ({
      type: "Feature" as const,
      geometry: { type: "Point" as const, coordinates },
      properties: { id, group, order: drawnLast[group] ?? 0 },
    })),
  };
}

// The map of what changed: a symbol per site. The list beside it says the
// same as text, so that the page serves without the map.
export default function ChangesMap({
  locale,
  sites,
  chosen,
  target,
  onChoose,
  onView,
}: Props) {
  const container = useRef<HTMLElement>(null);
  const map = useRef<MapLibreMap | null>(null);
  const [ready, setReady] = useState(false);
  const [problem, setProblem] = useState<"baseMap" | "map" | undefined>();
  const t = translator(locale);

  useEffect(() => {
    const element = container.current;
    if (element === null) {
      return;
    }
    let cancelled = false;
    let instance: MapLibreMap | undefined;
    // The base map follows the site's theme, even when it changes while the
    // page is open. A change before the map has loaded is made once it has.
    let theme = currentTheme();
    let loaded = false;
    const stopWatching = onThemeChange((next) => {
      theme = next;
      if (instance && loaded) {
        switchBaseMap(instance, next, locale, restyle(next));
      }
    });

    const drawn = theme;
    loadBaseMap(drawn, locale).then(({ style, failed }) => {
      if (cancelled) {
        return;
      }
      let created: MapLibreMap;
      try {
        created = new MapLibreMap({
          container: element,
          style,
          bounds: switzerland,
          maxBounds: mapLimits,
          // The position goes into the address, after `#map=`, so that a view
          // can be shared.
          hash: "map",
          attributionControl: false,
          dragRotate: false,
          pitchWithRotate: false,
          maxPitch: 0,
        });
      } catch (cause) {
        // Most often a browser without WebGL: the list stays.
        console.error("Creating the map failed:", cause);
        setProblem("map");
        return;
      }
      instance = created;
      map.current = created;
      if (failed) {
        setProblem("baseMap");
      }
      created.touchZoomRotate.disableRotation();
      created.addControl(
        new AttributionControl({
          customAttribution: mapCredits(locale).stations,
        }),
      );
      created.addControl(
        new NavigationControl({ showCompass: false }),
        "top-right",
      );
      // The visitor's position, only when they ask for it.
      created.addControl(
        new GeolocateControl({
          positionOptions: { enableHighAccuracy: true },
          trackUserLocation: false,
        }),
        "top-right",
      );
      // A tile that fails leaves a hole; before the map has loaded, any other
      // error means that the base map cannot be drawn. The sites still are.
      created.on("error", (event) => {
        console.error("Drawing the map failed:", event.error);
        if (!loaded && !("tile" in event) && !cancelled) {
          setProblem("baseMap");
        }
      });
      const look = () => {
        const bounds = created.getBounds();
        onView({
          west: bounds.getWest(),
          south: bounds.getSouth(),
          east: bounds.getEast(),
          north: bounds.getNorth(),
        });
      };
      created.on("moveend", look);
      created.on("resize", look);

      created.on("load", () => {
        loaded = true;
        created.once("remove", foldCreditsSoon(element));
        for (const group of changeGroups) {
          const image = symbolImage(group);
          if (image) {
            created.addImage(`change-${group}`, image, {
              pixelRatio: symbolRatio,
            });
          }
        }
        created.addSource("changes", {
          type: "geojson",
          data: toMapData([]),
        });
        const size: ExpressionSpecification = [
          "interpolate",
          ["linear"],
          ["zoom"],
          7,
          0.5,
          10,
          0.8,
          13,
          1,
        ];
        const layout: SymbolLayerSpecification["layout"] = {
          "icon-image": ["concat", "change-", ["get", "group"]],
          "icon-size": size,
          "icon-allow-overlap": true,
          "icon-ignore-placement": true,
          "symbol-sort-key": ["get", "order"],
        };
        created.addLayer({
          id: "changes",
          type: "symbol",
          source: "changes",
          layout,
        });
        created.addLayer({
          id: "chosen",
          type: "circle",
          source: "changes",
          filter: ["in", ["get", "id"], ["literal", []]],
          paint: {
            "circle-color": "rgba(0, 0, 0, 0)",
            "circle-radius": [
              "interpolate",
              ["linear"],
              ["zoom"],
              7,
              9,
              10,
              12.5,
              13,
              15.5,
            ],
            "circle-stroke-color": outline[drawn],
            "circle-stroke-width": 3,
          },
        });
        // Drawn again over the others, which may cover them.
        created.addLayer({
          id: "chosen-symbols",
          type: "symbol",
          source: "changes",
          filter: ["in", ["get", "id"], ["literal", []]],
          layout,
        });
        if (theme !== drawn) {
          switchBaseMap(created, theme, locale, restyle(theme));
        }
        look();
        setReady(true);
      });

      created.on("click", "changes", (event) => {
        const ids = new Set<string>();
        for (const { properties } of event.features ?? []) {
          if (typeof properties.id === "string") {
            ids.add(properties.id);
          }
        }
        if (ids.size > 0) {
          onChoose([...ids]);
        }
      });
      created.on("mouseenter", "changes", () => {
        created.getCanvas().style.cursor = "pointer";
      });
      created.on("mouseleave", "changes", () => {
        created.getCanvas().style.cursor = "";
      });
    });

    return () => {
      cancelled = true;
      stopWatching();
      map.current = null;
      setReady(false);
      instance?.remove();
    };
  }, [locale, onChoose, onView]);

  useEffect(() => {
    if (ready) {
      map.current
        ?.getSource<GeoJSONSource>("changes")
        ?.setData(toMapData(sites));
    }
  }, [ready, sites]);

  useEffect(() => {
    if (ready) {
      const ids = chosen.map((site) => site.id);
      for (const layer of ["chosen", "chosen-symbols"]) {
        map.current?.setFilter(layer, ["in", ["get", "id"], ["literal", ids]]);
      }
    }
  }, [ready, chosen]);

  useEffect(() => {
    const instance = map.current;
    if (ready && instance && target) {
      // On a small screen the map may have scrolled out of sight, above the
      // list; on a large one it stays beside it.
      const { top, height } = instance.getContainer().getBoundingClientRect();
      const middle = (top + height / 2) / window.innerHeight;
      if (middle < 0.15 || middle > 0.85) {
        instance.getContainer().scrollIntoView({ block: "center" });
      }
      instance.easeTo({
        center: target.coordinates,
        zoom: Math.max(instance.getZoom(), siteZoom),
      });
    }
  }, [ready, target]);

  return (
    <>
      <section
        ref={container}
        className="site-map absolute! inset-0"
        aria-label={t("changes.mapLabel")}
      />
      {problem && (
        <p
          role="status"
          className="absolute top-3 left-3 max-w-[calc(100%-5.5rem)] rounded-2xl bg-surface px-4 py-2.5 text-[0.875rem] font-semibold text-danger shadow-float"
        >
          {t(problem === "map" ? "changes.mapError" : "map.baseMapError")}
        </p>
      )}
    </>
  );
}
