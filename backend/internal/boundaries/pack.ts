// Makes the file that this package embeds from an edition of swisstopo's
// swissBOUNDARIES3D, downloaded as a zipped GeoPackage
// (docs/data-sources.md says where, and when a new one is due):
//
//   bun backend/internal/boundaries/pack.ts swissboundaries3d_2027-01_2056_5728.gpkg.zip
//
// It keeps the municipalities of Switzerland and the territories that belong
// to none, such as lakes, with their outline as published, without its
// heights and rounded to the centimetre: the source is accurate to half a
// metre. The same zip gives the same lines. It needs `unzip`.

import { Database } from "bun:sqlite";
import { mkdtemp, readdir, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";

// The cantons in the federal order, which numbers them from 1.
const cantons =
  "ZH BE LU UR SZ OW NW GL ZG FR SO BS BL SH AR AI SG GR AG TG TI VD VS NE GE JU".split(
    " ",
  );
const kinds: Record<string, string> = {
  Gemeindegebiet: "municipality",
  Kantonsgebiet: "cantonal",
  Kommunanz: "common",
};

// Decimals kept of a coordinate in metres.
const precision = 2;

// The outline as TWKB, the compact form PostGIS reads: each coordinate is
// written as its difference from the one before.
function outline(geometry: Uint8Array): Uint8Array {
  const view = new DataView(
    geometry.buffer,
    geometry.byteOffset,
    geometry.byteLength,
  );
  // A GeoPackage geometry is a header, with an optional extent whose size
  // the flags give, then a WKB geometry.
  const extent = [0, 32, 48, 48, 64][((geometry[3] ?? 0) >> 1) & 7];
  if (geometry[0] !== 0x47 || geometry[1] !== 0x50 || extent === undefined) {
    throw new Error("not a GeoPackage geometry");
  }
  let at = 8 + extent;
  let little = true;
  const uint = () => {
    at += 4;
    return view.getUint32(at - 4, little);
  };
  const double = () => {
    at += 8;
    return view.getFloat64(at - 8, little);
  };
  // Reads the header of a geometry of the type wanted, with heights.
  const open = (wanted: number) => {
    little = view.getUint8(at) === 1;
    at += 1;
    const type = uint();
    if (type !== wanted + 1000 && type !== (wanted | 0x80000000) >>> 0) {
      throw new Error(`geometry type ${type}, expected ${wanted} with heights`);
    }
    return uint();
  };

  const out: number[] = [];
  const unsigned = (value: number) => {
    while (value > 127) {
      out.push((value % 128) + 128);
      value = Math.floor(value / 128);
    }
    out.push(value);
  };
  const signed = (value: number) =>
    unsigned(value < 0 ? -value * 2 - 1 : value * 2);

  const polygons = open(6);
  // A multipolygon, its precision, and no optional part.
  out.push(6 | ((precision * 2) << 4), 0);
  unsigned(polygons);
  const last = [0, 0] as [number, number];
  for (let polygon = 0; polygon < polygons; polygon++) {
    const rings = open(3);
    unsigned(rings);
    for (let ring = 0; ring < rings; ring++) {
      const points: [number, number][] = [];
      for (let left = uint(); left > 0; left--) {
        const x = Math.round(double() * 10 ** precision);
        const y = Math.round(double() * 10 ** precision);
        double();
        const previous = points.at(-1);
        if (previous?.[0] !== x || previous[1] !== y) {
          points.push([x, y]);
        }
      }
      if (points.length < 4) {
        throw new Error("a ring vanishes once rounded");
      }
      unsigned(points.length);
      for (const [x, y] of points) {
        signed(x - last[0]);
        signed(y - last[1]);
        last[0] = x;
        last[1] = y;
      }
    }
  }
  return Uint8Array.from(out);
}

const [zip] = process.argv.slice(2);
const edition = zip?.match(/swissboundaries3d_(\d{4}-\d{2})_2056_/)?.[1];
if (zip === undefined || edition === undefined) {
  console.error(
    "Usage: bun pack.ts swissboundaries3d_<year>-<month>_2056_5728.gpkg.zip",
  );
  process.exit(2);
}

const directory = await mkdtemp(join(tmpdir(), "boundaries-"));
try {
  await Bun.$`unzip -q -j ${zip} -d ${directory}`;
  const [file] = (await readdir(directory)).filter((name) =>
    name.endsWith(".gpkg"),
  );
  if (file === undefined) {
    throw new Error("the zip holds no GeoPackage");
  }
  const source = new Database(join(directory, file), { readonly: true });
  const rows = source
    .query(
      `SELECT bfs_nummer AS number, kantonsnummer AS canton, objektart AS kind, name, geom
       FROM tlm_hoheitsgebiet WHERE icc = 'CH' ORDER BY bfs_nummer`,
    )
    .all() as {
    number: number;
    canton: number;
    kind: string;
    name: string;
    geom: Uint8Array;
  }[];
  const lines: object[] = [
    {
      edition,
      source: basename(zip),
      sha256: new Bun.CryptoHasher("sha256")
        .update(await Bun.file(zip).arrayBuffer())
        .digest("hex"),
      territories: rows.length,
    },
  ];
  for (const { number, canton, kind, name, geom } of rows) {
    if (cantons[canton - 1] === undefined || kinds[kind] === undefined) {
      throw new Error(`${name} (${number}): canton ${canton}, kind ${kind}`);
    }
    lines.push({
      number,
      canton: cantons[canton - 1],
      kind: kinds[kind],
      name,
      outline: Buffer.from(outline(geom)).toString("base64"),
    });
  }
  const target = join(import.meta.dir, "boundaries.ndjson.gz");
  const text = lines.map((line) => `${JSON.stringify(line)}\n`).join("");
  await Bun.write(target, Bun.gzipSync(text, { level: 9 }));
  console.log(
    `${target}: edition ${edition}, ${rows.length} territories, ${Bun.file(target).size} bytes`,
  );
} finally {
  await rm(directory, { recursive: true });
}
