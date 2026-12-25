import {
  type ApiClient,
  apiUrl,
  createApiClient,
  serverTimeoutMs,
} from "./client";
import { inTurn } from "./turns";

// Both are read on first use, so that a wrong address fails the request that
// needs it, with a message that says why.

// The origin of the public API, from SWISSCOVERAGE_API_URL: the one the
// browsers call, and the one the examples of the page about the API show.
export function publicApiUrl(): string {
  return apiUrl(process.env.SWISSCOVERAGE_API_URL);
}

// The origin this server calls the API at: SWISSCOVERAGE_SERVER_API_URL, such
// as the API's address inside a cluster, or the public one when it is not
// set. Browsers never see it.
export function serverApiUrl(): string {
  const value = process.env.SWISSCOVERAGE_SERVER_API_URL;
  if (value === undefined || value === "") {
    return publicApiUrl();
  }
  return apiUrl(value, "SWISSCOVERAGE_SERVER_API_URL");
}

let client: ApiClient | undefined;

// The client the pages use on the server.
export function api(): ApiClient {
  client ??= createApiClient(serverApiUrl(), serverTimeoutMs);
  return client;
}

// Comparing two days is the costliest answer a page waits for, about 0.1 s of
// database time over a month, and this server's calls do not pass the limit
// Cloudflare sets per address. Two at a time leave the API's connections to
// the other pages, however many visitors ask.
export const comparisonTurn = inTurn(2, 20);

// Counting the cells reads every one of them, about 0.05 s on several
// processors: the same limit, for the same reason.
export const cellCountTurn = inTurn(2, 20);
