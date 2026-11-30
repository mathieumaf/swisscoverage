import { defineMiddleware } from "astro:middleware";

// How long each response the server renders may be kept, by browsers and by
// a cache in front of the site such as Cloudflare's (decision 32), when the
// page did not say it itself. A page is asked again each time, since it
// shows the data of the day and names the scripts and styles of the build
// that rendered it. An error is never kept: during an update both builds
// answer for a few seconds, and a page of the new one may ask the old one
// for a script it lacks, a 404 that must not outlive the update. The
// scripts and styles themselves are not rendered here: the server sends
// them as files, which their name, a hash of their content, lets browsers
// keep for a year.
export const onRequest = defineMiddleware(async (_context, next) => {
  const response = await next();
  if (response.headers.has("Cache-Control")) {
    return response;
  }
  const cacheControl = response.status < 400 ? "no-cache" : "no-store";
  try {
    response.headers.set("Cache-Control", cacheControl);
    return response;
  } catch {
    // The headers of a response made by Response.redirect cannot change.
    const copy = new Response(response.body, response);
    copy.headers.set("Cache-Control", cacheControl);
    return copy;
  }
});
