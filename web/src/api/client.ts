import createClient from "openapi-fetch";
import type { paths } from "./schema";

// The API that `swisscoverage serve` answers on this machine by default.
export const defaultApiUrl = "http://127.0.0.1:8080";

// How long the server waits for the API before it gives up on a request. The
// browser waits longer for the list of every station: about 700 KB once
// compressed, which a slow phone connection needs time to receive.
export const serverTimeoutMs = 5_000;
export const browserTimeoutMs = 60_000;

// The origin of the API, read from a setting of the server, named by
// `setting` in the errors: SWISSCOVERAGE_API_URL or
// SWISSCOVERAGE_SERVER_API_URL (see ./server.ts). Nothing a visitor sends
// changes it. It must be an http or https origin, without a path, a query or
// credentials, since the paths of the contract already start with /v1.
export function apiUrl(
  value: string | undefined,
  setting = "SWISSCOVERAGE_API_URL",
): string {
  if (value === undefined || value === "") {
    return defaultApiUrl;
  }
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new Error(`${setting} is not a URL`);
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") {
    throw new Error(`${setting} must use http or https`);
  }
  if (url.username !== "" || url.password !== "") {
    throw new Error(`${setting} must not contain credentials`);
  }
  if (url.pathname !== "/" || url.search !== "" || url.hash !== "") {
    throw new Error(
      `${setting} must be an origin, such as https://api.example.org`,
    );
  }
  return url.origin;
}

// A client of the public API, typed by the contract in openapi.json, for the
// server and for the browser. It never follows a redirect, which could lead
// to another origin or out of the contract.
export function createApiClient(baseUrl: string, timeoutMs: number) {
  return createClient<paths>({
    baseUrl,
    fetch: (request) =>
      fetch(request, {
        redirect: "error",
        signal: AbortSignal.timeout(timeoutMs),
      }),
  });
}

export type ApiClient = ReturnType<typeof createApiClient>;
