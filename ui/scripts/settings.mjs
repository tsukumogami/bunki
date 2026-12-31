// How esbuild makes the page's scripts: what build.mjs builds dist/ with, and
// desktop/test/feedworker.test.mjs the client it puts into the packaged app's
// page, so that both come out the same. It imports no esbuild, since the
// desktop app has one of its own.
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

/** The ui/ folder, which every path below starts from. */
export const root = join(dirname(fileURLToPath(import.meta.url)), "..");

/** The feed's worker, an entry point of its own. */
export const WORKER_ENTRY = "src/feed/worker.ts";

export const settings = {
  absWorkingDir: root,
  entryNames: "[name]-[hash]",
  assetNames: "[name]-[hash]",
  loader: { ".woff2": "file" },
  bundle: true,
  minify: true,
  format: "esm",
  target: "es2022",
  jsx: "automatic",
  define: { "process.env.NODE_ENV": '"production"' },
  legalComments: "none",
};
