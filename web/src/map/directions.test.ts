import { describe, expect, test } from "bun:test";
import {
  groupDirections,
  inSector,
  sectorDistance,
  sectorHalfAngle,
  sectorImage,
  sectorImageName,
  sectorImages,
  sectorMaxRadius,
  sectorMinRadius,
  sectorRadiusAt,
  sectorSize,
} from "./directions";

// A cell as MapLibre gives it back from the tiles' layer `cells`.
function cell(
  row: number,
  properties: Record<string, unknown>,
  coordinates: [number, number] = [6.98001, 47.07217],
) {
  return {
    geometry: { type: "Point", coordinates },
    properties: {
      operator: "swisscom",
      file: "antenna-database_swisscom_2026-10-12.xlsx",
      received: "2026-12-04",
      row,
      stationId: "2565166_1213564_Swisscom VILR",
      ...properties,
    },
  };
}

describe("groupDirections", () => {
  test("makes one direction per station and azimuth", () => {
    const { features } = groupDirections([
      cell(1, { azimuth: 10, band: "700" }),
      cell(2, { azimuth: 10, band: "3600" }),
      cell(3, { azimuth: 195 }),
      // Another operator's station at the same place, the same way.
      cell(4, {
        operator: "sunrise",
        file: "antenna-database_sunrise_2026-09-02.xlsx",
        azimuth: 10,
        stationId: "2565166_1213563_Sunrise NE074-1",
      }),
    ]);
    expect(features.map((feature) => feature.properties)).toEqual([
      {
        operator: "swisscom",
        stationId: "2565166_1213564_Swisscom VILR",
        azimuth: 10,
      },
      {
        operator: "swisscom",
        stationId: "2565166_1213564_Swisscom VILR",
        azimuth: 195,
      },
      {
        operator: "sunrise",
        stationId: "2565166_1213563_Sunrise NE074-1",
        azimuth: 10,
      },
    ]);
  });

  test("makes one direction of a cell two tiles hold", () => {
    const { features } = groupDirections([
      cell(7, { azimuth: 90 }),
      cell(7, { azimuth: 90 }),
    ]);
    expect(features).toHaveLength(1);
  });

  test("draws a station's directions from its point", () => {
    const station: [number, number] = [6.98001, 47.07217];
    const { features } = groupDirections(
      [
        cell(1, { azimuth: 90 }, [6.98002, 47.07218]),
        cell(2, { azimuth: 90 }, [6.98011, 47.07217]),
      ],
      (id) => (id === "2565166_1213564_Swisscom VILR" ? station : undefined),
    );
    expect(features).toHaveLength(1);
    expect(features[0]?.geometry.coordinates).toEqual(station);
  });

  test("draws from the first cell a station the browser does not know", () => {
    const { features } = groupDirections([
      cell(1, { azimuth: 90 }, [6.980012, 47.072171]),
      cell(2, { azimuth: 90 }, [6.98011, 47.07217]),
    ]);
    expect(features.map((feature) => feature.geometry.coordinates)).toEqual([
      [6.98001, 47.07217],
    ]);
  });

  test("keeps apart cells without a station more than a metre apart", () => {
    const loose = { stationId: undefined, noStation: "noSite" };
    const { features } = groupDirections([
      cell(1, { azimuth: 90, ...loose }, [6.98001, 47.07217]),
      cell(2, { azimuth: 90, ...loose }, [6.980012, 47.072171]),
      cell(3, { azimuth: 90, ...loose }, [6.98011, 47.07217]),
      // Another reason, at the same place and the same way: one sector.
      cell(4, { azimuth: 90, stationId: undefined, noStation: "noCode" }),
    ]);
    expect(features.map((feature) => feature.geometry.coordinates)).toEqual([
      [6.98001, 47.07217],
      [6.98011, 47.07217],
    ]);
  });

  test("counts once a cell without a station that two zooms place apart", () => {
    // A parent tile kept beside its child gives the same row, a metre off.
    const loose = { azimuth: 90, stationId: undefined, noStation: "noSite" };
    const { features } = groupDirections([
      cell(1, loose, [6.98001, 47.07217]),
      cell(1, loose, [6.98002, 47.07217]),
    ]);
    expect(features).toHaveLength(1);
    // The same row of the file received again, corrected: both kept.
    const again = groupDirections([
      cell(1, loose, [6.98001, 47.07217]),
      cell(1, { ...loose, azimuth: 100, received: "2026-12-05" }),
    ]);
    expect(again.features).toHaveLength(2);
  });

  test("keeps why cells have no station, apart from those that have one", () => {
    const { features } = groupDirections([
      cell(1, { azimuth: 90, stationId: undefined, noStation: "noCode" }),
      cell(2, { azimuth: 90, stationId: undefined, noStation: "noCode" }),
      cell(3, { azimuth: 90 }),
    ]);
    expect(features.map((feature) => feature.properties)).toEqual([
      { operator: "swisscom", noStation: "noCode", azimuth: 90 },
      {
        operator: "swisscom",
        stationId: "2565166_1213564_Swisscom VILR",
        azimuth: 90,
      },
    ]);
  });

  test("leaves out a cell without an azimuth or a position", () => {
    const { features } = groupDirections([
      cell(1, {}),
      { geometry: { type: "LineString", coordinates: [] }, properties: {} },
      { geometry: { type: "Point" }, properties: null },
    ]);
    expect(features).toEqual([]);
  });
});

describe("sectorImage", () => {
  test("is a sector pointing up from the image's centre, outlined", () => {
    const { width, height, data } = sectorImage("#2563eb", false, "light");
    expect(width).toBe(height);
    const pixel = (column: number, row: number) => [
      ...data.slice((row * width + column) * 4, (row * width + column) * 4 + 4),
    ];
    const centre = width / 2;
    // Inside: the operator's colour, translucent.
    const inside = pixel(centre, centre - 120);
    expect(inside.slice(0, 3)).toEqual([0x25, 0x63, 0xeb]);
    expect(inside[3]).toBeGreaterThan(40);
    expect(inside[3]).toBeLessThan(120);
    // On the arc: the outline, opaque.
    expect(pixel(centre, centre - 190)[3]).toBe(255);
    // Below the apex: nothing.
    expect(pixel(centre, centre + 20)[3]).toBe(0);
    // The same on either side of the axis.
    expect(pixel(centre - 30, centre - 80)).toEqual(
      pixel(centre + 29, centre - 80),
    );
  });

  test("is white inside, hollow, for cells no station has", () => {
    const { width, data } = sectorImage("#2563eb", true, "light");
    const centre = width / 2;
    const offset = ((centre - 120) * width + centre) * 4;
    expect([...data.slice(offset, offset + 3)]).toEqual([255, 255, 255]);
  });

  test("is near black inside, hollow, in the dark theme", () => {
    const { width, data } = sectorImage("#2563eb", true, "dark");
    const centre = width / 2;
    const offset = ((centre - 120) * width + centre) * 4;
    expect([...data.slice(offset, offset + 3)]).toEqual([0x0f, 0x11, 0x15]);
    // The outline keeps the operator's colour.
    const arc = ((centre - 190) * width + centre) * 4;
    expect([...data.slice(arc, arc + 3)]).toEqual([0x25, 0x63, 0xeb]);
  });

  test("is drawn for each operator, filled and hollow", () => {
    const names = sectorImages("dark").map((image) => image.name);
    expect(names).toContain(sectorImageName("salt", true));
    expect(names).toContain(sectorImageName("other", false));
    expect(names).toHaveLength(10);
  });

  test("measures the distance to the sector", () => {
    const sin = Math.sin(Math.PI / 6);
    const cos = Math.cos(Math.PI / 6);
    // Inside, on the axis: the nearest edge is a side, 5 sin 30° away.
    expect(sectorDistance(0, 5, sin, cos, 10)).toBeCloseTo(-2.5, 5);
    expect(sectorDistance(0, 12, sin, cos, 10)).toBeCloseTo(2, 5);
    expect(sectorDistance(0, -3, sin, cos, 10)).toBeCloseTo(3, 5);
  });
});

describe("inSector", () => {
  test("holds a click along the azimuth, within the radius", () => {
    // 195°: south, a little west; down the screen is south.
    expect(inSector(-5, 30, 195, 40)).toBe(true);
    expect(inSector(-5, 50, 195, 40)).toBe(false);
    // North of the apex: another direction's.
    expect(inSector(0, -30, 195, 40)).toBe(false);
  });

  test("measures the angle across north", () => {
    // 350° and a click at 10°: 20° apart, within the half-angle.
    expect(sectorHalfAngle).toBeGreaterThan(20);
    const angle = (10 * Math.PI) / 180;
    expect(inSector(30 * Math.sin(angle), -30 * Math.cos(angle), 350, 40)).toBe(
      true,
    );
  });

  test("holds on a turned map", () => {
    // 355° on a map turned to -165° points to 160° on the screen, past what
    // a bearing from atan2 can reach: a click at -179° is 21° from it.
    const angle = (-179 * Math.PI) / 180;
    expect(
      inSector(30 * Math.sin(angle), -30 * Math.cos(angle), 355 - -165, 40),
    ).toBe(true);
  });

  test("keeps its length on the ground, within bounds", () => {
    // About 60 m at zoom 15, where a pixel is about 1.64 m.
    expect(sectorRadiusAt(15)).toBeCloseTo(36.7, 1);
    // Twice as long on the screen one zoom further.
    expect(sectorRadiusAt(16)).toBeCloseTo(2 * sectorRadiusAt(15), 5);
    expect(sectorRadiusAt(12)).toBe(sectorMinRadius);
    expect(sectorRadiusAt(20)).toBe(sectorMaxRadius);
  });

  test("is drawn as long as a click measures it", () => {
    const [operator, interpolation, input, z0, s0, z1, s1] =
      sectorSize() as unknown as [
        string,
        unknown,
        unknown,
        number,
        number,
        number,
        number,
      ];
    expect([operator, interpolation, input]).toEqual([
      "interpolate",
      ["exponential", 2],
      ["zoom"],
    ]);
    // At size 1, MapLibre draws the image at its own size, divided by its
    // pixel ratio: the longest sector.
    const radius = (zoom: number) =>
      sectorMaxRadius *
      (zoom <= z0
        ? s0
        : zoom >= z1
          ? s1
          : s0 + ((s1 - s0) * (2 ** (zoom - z0) - 1)) / (2 ** (z1 - z0) - 1));
    for (const zoom of [12, 13.5, 14, 14.7, 15, 16, 16.2, 17, 19]) {
      expect(radius(zoom)).toBeCloseTo(sectorRadiusAt(zoom), 5);
    }
  });
});
