import { describe, expect, test } from "bun:test";
import { addDays, readPeriod, shortcuts, swissDay } from "./period";

const archive = { first: "2026-11-23", latest: "2027-02-10" };
const read = (search: string) =>
  readPeriod(new URLSearchParams(search), archive);

describe("swissDay", () => {
  test("gives the day in Switzerland, in winter and in summer", () => {
    expect(swissDay(new Date("2026-12-23T22:01:15Z"))).toBe("2026-12-23");
    expect(swissDay(new Date("2027-07-01T22:01:15Z"))).toBe("2027-07-02");
  });
});

describe("addDays", () => {
  test("crosses months, years and leap days", () => {
    expect(addDays("2027-01-10", -30)).toBe("2026-12-11");
    expect(addDays("2028-03-01", -1)).toBe("2028-02-29");
  });
});

describe("readPeriod", () => {
  test("shows the last 30 days by default", () => {
    expect(read("")).toEqual({ from: "2027-01-11", to: "2027-02-10" });
  });

  test("reads the days of the address", () => {
    expect(read("from=2026-12-01&to=2026-12-24")).toEqual({
      from: "2026-12-01",
      to: "2026-12-24",
    });
  });

  test("counts the 30 days back from the last day asked for", () => {
    expect(read("to=2027-01-31")).toEqual({
      from: "2027-01-01",
      to: "2027-01-31",
    });
  });

  test("brings a day the archive does not hold back to its nearest", () => {
    expect(read("from=1999-01-01&to=2099-01-01")).toEqual({
      from: archive.first,
      to: archive.latest,
    });
    expect(read("from=2099-01-01")).toEqual({
      from: archive.latest,
      to: archive.latest,
    });
    expect(read("to=2026-12-01")).toEqual({
      from: archive.first,
      to: "2026-12-01",
    });
  });

  test("swaps two days in the wrong order", () => {
    expect(read("from=2027-01-02&to=2026-12-02")).toEqual({
      from: "2026-12-02",
      to: "2027-01-02",
    });
  });

  test("ignores what is not a day", () => {
    for (const day of ["", "zz", "2027-02-30", "2027-1-1", "2027-13-01"]) {
      expect(read(`from=${day}`)).toEqual(read(""));
      expect(read(`to=${day}`)).toEqual(read(""));
    }
  });
});

describe("shortcuts", () => {
  test("goes back a week, 30 days, and to the first snapshot", () => {
    expect(shortcuts(archive)).toEqual([
      { key: "week", from: "2027-02-03" },
      { key: "month", from: "2027-01-11" },
      { key: "all", from: "2026-11-23" },
    ]);
  });

  test("leaves out those as long as the archive, or longer", () => {
    expect(
      shortcuts({ first: "2026-11-23", latest: "2026-12-23" }).map(
        ({ key }) => key,
      ),
    ).toEqual(["week", "all"]);
    expect(
      shortcuts({ first: "2026-11-23", latest: "2026-11-23" }).map(
        ({ key }) => key,
      ),
    ).toEqual(["all"]);
  });
});
