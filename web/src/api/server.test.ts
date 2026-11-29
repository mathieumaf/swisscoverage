import { afterEach, describe, expect, test } from "bun:test";
import { defaultApiUrl } from "./client";
import { publicApiUrl, serverApiUrl } from "./server";

const settings = ["SWISSCOVERAGE_API_URL", "SWISSCOVERAGE_SERVER_API_URL"];
const previous = Object.fromEntries(
  settings.map((name) => [name, process.env[name]]),
);

afterEach(() => {
  for (const name of settings) {
    const value = previous[name];
    if (value === undefined) {
      delete process.env[name];
    } else {
      process.env[name] = value;
    }
  }
});

function set(publicValue?: string, serverValue?: string) {
  for (const [name, value] of [
    ["SWISSCOVERAGE_API_URL", publicValue],
    ["SWISSCOVERAGE_SERVER_API_URL", serverValue],
  ] as const) {
    if (value === undefined) {
      delete process.env[name];
    } else {
      process.env[name] = value;
    }
  }
}

describe("the origins of the API", () => {
  test("default to the local API", () => {
    set();
    expect(publicApiUrl()).toBe(defaultApiUrl);
    expect(serverApiUrl()).toBe(defaultApiUrl);
  });

  test("the server calls the public origin unless told another", () => {
    set("https://api.example.org");
    expect(serverApiUrl()).toBe("https://api.example.org");
    set("https://api.example.org", "");
    expect(serverApiUrl()).toBe("https://api.example.org");
  });

  test("the server's own origin leaves the public one alone", () => {
    set("https://api.example.org", "http://api.internal:8080");
    expect(serverApiUrl()).toBe("http://api.internal:8080");
    expect(publicApiUrl()).toBe("https://api.example.org");
  });

  test("a wrong origin names its setting", () => {
    set("https://api.example.org", "http://api.internal:8080/v1");
    expect(() => serverApiUrl()).toThrow(/^SWISSCOVERAGE_SERVER_API_URL /);
    expect(publicApiUrl()).toBe("https://api.example.org");
    set("ftp://api.example.org", "http://api.internal:8080");
    expect(() => publicApiUrl()).toThrow(/^SWISSCOVERAGE_API_URL /);
    expect(serverApiUrl()).toBe("http://api.internal:8080");
  });
});
