// Fails unless every dependency in package.json is pinned to one exact
// version, so the lockfile and package.json can't drift apart silently.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8"));
const exact = /^\d+\.\d+\.\d+$/;
let bad = 0;
for (const field of ["dependencies", "devDependencies", "optionalDependencies", "peerDependencies"]) {
  for (const [name, version] of Object.entries(pkg[field] ?? {})) {
    if (!exact.test(version)) {
      console.error(`${field}.${name} is "${version}", not an exact version`);
      bad++;
    }
  }
}
if (bad > 0) {
  process.exit(1);
}
console.log("every dependency is pinned to an exact version");
