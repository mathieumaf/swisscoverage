// Starts the production build's server, and stops it when asked to.
//
// The standalone server of @astrojs/node does not handle SIGTERM. Run as the
// first process of a container, which receives no default handling of
// signals, it ignored the request to stop until it was killed, cutting the
// requests in progress. Here SIGTERM and SIGINT stop new connections, let
// the requests in progress finish, and exit, or exit anyway after a delay.
//
// `bun run preview` and the web image both run this file, after
// `bun run build`.

interface Entry {
  startServer(): {
    server: { server: import("node:http").Server };
    done: Promise<void>;
  };
}

// The longest a request in progress may keep the server from exiting. Below
// the 30 seconds Kubernetes waits by default before it kills a container.
const stopDelayMs = 20_000;

// The server starts here, not when its module loads.
process.env.ASTRO_NODE_AUTOSTART = "disabled";
const entry = new URL("./dist/server/entry.mjs", import.meta.url).href;
const { startServer } = (await import(entry)) as Entry;
const { server, done } = startServer();

done.then(
  () => process.exit(0),
  (cause: unknown) => {
    console.error(cause);
    process.exit(1);
  },
);

let stopping = false;
function stop(signal: string): void {
  if (stopping) {
    return;
  }
  stopping = true;
  console.log(
    `Received ${signal}: stopping once the requests in progress end.`,
  );
  server.server.close();
  server.server.closeIdleConnections();
  setTimeout(() => {
    console.error("Requests still in progress: stopping anyway.");
    process.exit(1);
  }, stopDelayMs).unref();
}

process.on("SIGTERM", () => stop("SIGTERM"));
process.on("SIGINT", () => stop("SIGINT"));
