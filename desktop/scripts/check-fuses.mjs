// Reads the Electron fuses of a packaged bunki and checks the ones
// electron-builder.yml sets: RunAsNode, EnableNodeOptionsEnvironmentVariable
// and EnableNodeCliInspectArguments off, OnlyLoadAppFromAsar and
// EnableEmbeddedAsarIntegrityValidation on. It prints each one's state and
// exits 1, naming every fuse that's wrong, when any is. check-deb.sh,
// check-tar.sh and check-zip.sh run it.
//
// Usage: node scripts/check-fuses.mjs <the bunki binary, or bunki.app on macOS>
import fuses from "@electron/fuses";

const { FuseV1Options, getCurrentFuseWire } = fuses;

// The wire holds each fuse as one character: "1" on, "0" off. The package
// doesn't export these values.
const FuseState = { ENABLE: "1".charCodeAt(0), DISABLE: "0".charCodeAt(0) };

const want = {
  RunAsNode: FuseState.DISABLE,
  EnableNodeOptionsEnvironmentVariable: FuseState.DISABLE,
  EnableNodeCliInspectArguments: FuseState.DISABLE,
  OnlyLoadAppFromAsar: FuseState.ENABLE,
  EnableEmbeddedAsarIntegrityValidation: FuseState.ENABLE,
};
const words = { [FuseState.ENABLE]: "enabled", [FuseState.DISABLE]: "disabled" };

if (process.argv.length !== 3) {
  console.error("usage: node scripts/check-fuses.mjs <the bunki binary, or bunki.app on macOS>");
  process.exit(2);
}
const app = process.argv[2];

let wire;
try {
  wire = await getCurrentFuseWire(app);
} catch (err) {
  console.error(`check-fuses: can't read the fuses of ${app}: ${err.message}`);
  process.exit(1);
}

let ok = true;
for (const [name, state] of Object.entries(want)) {
  const got = wire[FuseV1Options[name]];
  const gotWord = words[got] ?? (got === undefined ? "absent" : `in state ${got}`);
  if (got === state) {
    console.log(`check-fuses: ${name} is ${gotWord}`);
  } else {
    console.error(`check-fuses: ${name} is ${gotWord}, not ${words[state]}`);
    ok = false;
  }
}
process.exit(ok ? 0 : 1);
