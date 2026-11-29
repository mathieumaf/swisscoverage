import type { APIRoute } from "astro";

// The probe of Kubernetes, or of whatever runs the website: 200 while the
// server answers. It calls nothing, not even the API, without which the
// pages still answer and say so. Never cached.
export const GET: APIRoute = () =>
  new Response("ok\n", {
    headers: {
      "Content-Type": "text/plain; charset=utf-8",
      "Cache-Control": "no-store",
    },
  });
