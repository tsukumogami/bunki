// Computes the contrast of every pair in contrast.json from src/tokens.css,
// in light and in dark, and fails when a text pair is under 4.5:1 or a mark
// pair under 3:1. It also fails on a colour token that is in no pair and
// not on the decorative list, so a new colour can't go unchecked, and on a
// token file the reader in css.mjs refuses.
//
//   node scripts/contrast.mjs              check the committed tokens
//   node scripts/contrast.mjs --self-test  plant failing pairs and check they're caught
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { checkContrast, contrastRatio, CssError } from "./css.mjs";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

function run(source, config, file) {
  try {
    return checkContrast(source, config, file);
  } catch (err) {
    if (err instanceof CssError) {
      return { lines: [], failures: [err.message] };
    }
    throw err;
  }
}

// A grey whose contrast with `against` is at least `from` and under `to`.
function greyWith(against, from, to) {
  for (let v = 0; v < 256; v++) {
    const hex = `#${v.toString(16).padStart(2, "0").repeat(3).toUpperCase()}`;
    const ratio = contrastRatio(hex, against);
    if (ratio >= from && ratio < to) {
      return hex;
    }
  }
  throw new Error(`no grey is between ${from}:1 and ${to}:1 against ${against}`);
}

function selfTest() {
  const tokens = (light, dark) => `:root {
  --bg: #FFFFFF;
  --fg: #000000;
  --dot: #000000;
  --rule: #CCCCCC;
  --same: var(--bg);
  --f-ui: "Some Face", sans-serif;
  --s-1: 4px;
${light}
}
@media (prefers-color-scheme: dark) {
  :root {
    --bg: #000000;
    --fg: #FFFFFF;
    --dot: #FFFFFF;
${dark}
  }
}
`;
  const config = {
    pairs: [
      { fg: "--fg", bg: "--bg", kind: "text" },
      { fg: "--dot", bg: "--bg", kind: "mark" },
    ],
    decorative: ["--rule", "--same"],
  };
  const text44 = [4.4, 4.5];
  const mark29 = [2.9, 3];
  const plants = [
    { name: "nothing planted", source: tokens("", ""), config, expect: null },
    {
      name: "a text pair at 4.4:1 in light",
      source: tokens(`  --fg: ${greyWith("#FFFFFF", ...text44)};`, "").replace("  --fg: #000000;\n", ""),
      config,
      expect: /^light: --fg on --bg is 4\.4\d:1 \(text, needs 4\.5:1\): too low$/,
    },
    {
      name: "a text pair at 4.4:1 in dark",
      source: tokens("", "").replace("    --fg: #FFFFFF;", `    --fg: ${greyWith("#000000", ...text44)};`),
      config,
      expect: /^dark: --fg on --bg is 4\.4\d:1 \(text, needs 4\.5:1\): too low$/,
    },
    {
      name: "a mark pair at 2.9:1 in light",
      source: tokens("", "").replace("  --dot: #000000;", `  --dot: ${greyWith("#FFFFFF", ...mark29)};`),
      config,
      expect: /^light: --dot on --bg is 2\.9\d:1 \(mark, needs 3:1\): too low$/,
    },
    {
      name: "a mark pair at 2.9:1 in dark",
      source: tokens("", "").replace("    --dot: #FFFFFF;", `    --dot: ${greyWith("#000000", ...mark29)};`),
      config,
      expect: /^dark: --dot on --bg is 2\.9\d:1 \(mark, needs 3:1\): too low$/,
    },
    {
      name: "a colour token in no pair and not decorative",
      source: tokens("  --stray: #123456;", ""),
      config,
      expect: /^--stray is a colour token in no pair/,
    },
    {
      name: "an alias token in no pair and not decorative",
      source: tokens("", ""),
      config: { ...config, decorative: ["--rule"] },
      expect: /^--same is a colour token in no pair/,
    },
    {
      name: "a pair naming a token that isn't there",
      source: tokens("", ""),
      config: { ...config, pairs: [...config.pairs, { fg: "--gone", bg: "--bg", kind: "text" }] },
      expect: /^--gone in the pair --gone on --bg is not a colour token$/,
    },
    {
      name: "a pair with a kind that isn't text or mark",
      source: tokens("", ""),
      config: { ...config, pairs: [...config.pairs, { fg: "--fg", bg: "--bg", kind: "large" }] },
      expect: /^a pair needs fg, bg and a kind of text or mark/,
    },
    {
      name: "a three-digit hex value",
      source: tokens("  --short: #FFF;", ""),
      config,
      expect: /^plant\.css:9: --short: #FFF is not a six-digit hex colour/,
    },
    {
      name: "a colour function as a value",
      source: tokens("  --mixed: rgb(0, 0, 0);", ""),
      config,
      expect: /^plant\.css:9: --mixed: rgb\(0, 0, 0\) is not a six-digit hex colour/,
    },
    {
      name: "a length that isn't in pixels",
      source: tokens("  --s-2: 0.5rem;", ""),
      config,
      expect: /^plant\.css:9: --s-2: 0\.5rem is not a six-digit hex colour/,
    },
    {
      name: "a font stack under a name that isn't a font token",
      source: tokens('  --stack: "Some Face", sans-serif;', ""),
      config,
      expect: /^plant\.css:9: --stack: /,
    },
    {
      name: "a font name that starts with two dashes",
      source: tokens("  --f-some: --apple-system, sans-serif;", ""),
      config,
      expect: /^plant\.css:9: --f-some: --apple-system, sans-serif is not a six-digit hex colour/,
    },
    {
      name: "a var() of a token that isn't there",
      source: tokens("  --lost: var(--nowhere);", ""),
      config: { ...config, decorative: [...config.decorative, "--lost"] },
      expect: /^plant\.css:9: --lost is a var\(\) of --nowhere, which is not a token$/,
    },
    {
      name: "a rule that isn't a :root block",
      source: `${tokens("", "")}.dark { --bg: #000000; }\n`,
      config,
      expect: /^plant\.css:19: the token file holds :root blocks only/,
    },
  ];
  let bad = 0;
  for (const plant of plants) {
    const { failures } = run(plant.source, plant.config, "plant.css");
    const ok = plant.expect === null ? failures.length === 0 : failures.length === 1 && plant.expect.test(failures[0]);
    if (!ok) {
      bad++;
      console.error(`contrast self-test: ${plant.name}: expected ${plant.expect ?? "no failure"}, got:`);
      for (const failure of failures) {
        console.error(`  ${failure}`);
      }
      if (failures.length === 0) {
        console.error("  no failure");
      }
    }
  }
  if (bad > 0) {
    console.error(`contrast self-test: ${bad} of ${plants.length} plants went wrong`);
    process.exit(1);
  }
  console.log(`contrast self-test: ${plants.length} plants, each reported as expected`);
}

if (process.argv.includes("--self-test")) {
  selfTest();
} else {
  const file = "src/tokens.css";
  const source = readFileSync(join(root, file), "utf8");
  const config = JSON.parse(readFileSync(join(root, "contrast.json"), "utf8"));
  const { lines, failures } = run(source, config, file);
  for (const line of lines) {
    console.log(line);
  }
  if (failures.length > 0) {
    for (const failure of failures) {
      console.error(`contrast: ${failure}`);
    }
    console.error(`contrast: ${failures.length} problem${failures.length === 1 ? "" : "s"}`);
    process.exit(1);
  }
  console.log(`contrast: ${lines.length} checks passed`);
}
