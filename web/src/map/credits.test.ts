import { describe, expect, test } from "bun:test";
import { locales } from "../i18n/locales";
import { mapCredits } from "./credits";

describe("mapCredits", () => {
  test("the credit with the cells holds the one without, in every language", () => {
    // MapLibre then shows only the longer one while the cells are drawn.
    for (const locale of locales) {
      const { stations, cells } = mapCredits(locale);
      expect(cells).not.toBe(stations);
      expect(cells.startsWith(stations)).toBe(true);
      expect(stations).toContain(
        'href="https://data.geo.admin.ch/browser/index.html#/collections/ch.bakom.standorte-mobilfunkanlagen"',
      );
      expect(cells).not.toContain("{");
    }
  });
});
