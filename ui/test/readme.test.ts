// The README's "Start your first task" gives a workspace name and a repository
// address to type into the make form. Both are read from the README and
// handed to the form's own check exactly as printed, so a value the form
// would refuse fails here rather than in front of a newcomer. The steps'
// control names are held to the page's own words the same way.
import { strict as assert } from "node:assert";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { CHOOSE_HEADING, MAKE_WORKSPACE } from "../src/Chooser";
import { checkFields, hasErrors, REPO_LINE, type FieldErrors } from "../src/MakeForm";

const README = readFileSync("../README.md", "utf8");

// firstTask is the text of the README's section on the first task, and fails
// when no section has that heading.
function firstTask(readme: string): string {
  const [, section] = readme.split("\n## Start your first task\n");
  assert.ok(section !== undefined, 'the README has no "Start your first task" heading');
  return section.split("\n## ")[0] ?? "";
}

// typedInto is what the section says to type in the field with that label,
// and fails when no step names the field.
function typedInto(readme: string, field: string): string {
  const escaped = field.replace(/[()]/g, "\\$&");
  const found = new RegExp(`In \\*\\*${escaped}\\*\\*, type\\s+\`([^\`]*)\``).exec(firstTask(readme));
  assert.ok(found?.[1] !== undefined, `no step says what to type in "${field}"`);
  return found[1];
}

// formSays is the make form's check of what the README says to type, with the
// folder the form would fill in.
function formSays(readme: string): FieldErrors {
  const name = typedInto(readme, "Workspace name");
  return checkFields({ name, repos: typedInto(readme, "Repositories (one per line)"), folder: `/home/newcomer/${name}` });
}

test("the make form accepts the name and the repository address the README gives", () => {
  const errors = formSays(README);
  assert.deepEqual(errors.lines, []);
  assert.equal(hasErrors(errors), false, JSON.stringify(errors));
  // The form's check is loose about addresses, so the shape a clone with no
  // sign-in needs is held here.
  assert.match(typedInto(README, "Repositories (one per line)"), /^https:\/\/github\.com\/[\w.-]+\/[\w.-]+$/);
});

test("a bad address planted in the README is refused", () => {
  const address = typedInto(README, "Repositories (one per line)");
  const planted = README.replace(`type\n   \`${address}\``, `type\n   \`-${address}\``);
  assert.notEqual(planted, README, "the bad address wasn't planted");
  assert.deepEqual(formSays(planted).lines, [{ line: 1, sentence: REPO_LINE }]);
});

test("a README without the heading or the step fails rather than passing", () => {
  assert.throws(() => formSays(README.replace("## Start your first task", "## Your first task")), /no "Start your first task" heading/);
  assert.throws(() => formSays(README.replace("**Repositories (one per line)**", "**Repositories**")), /no step says what to type/);
});

test("the controls the README names are the page's own words", () => {
  const section = firstTask(README);
  const source = readdirSync("src")
    .filter((f) => f.endsWith(".tsx"))
    .map((f) => readFileSync(`src/${f}`, "utf8"))
    .join("\n");
  assert.ok(section.includes(`"${CHOOSE_HEADING}"`), "the chooser's heading isn't the one the README quotes");
  assert.ok(section.includes(`**${MAKE_WORKSPACE}**`), "the chooser's button isn't the one the README names");
  const named = [...section.matchAll(/\*\*([^*]+)\*\*/g)].map((m) => (m[1] ?? "").replace(/\s+/g, " "));
  assert.ok(named.length >= 8, `only ${named.length} controls named`);
  for (const words of new Set(named)) {
    // A control's words stand in the source as a whole string or as the whole
    // text of an element.
    const escaped = words.replace(/[()?]/g, "\\$&");
    assert.match(source, new RegExp(`["'>]\\s*${escaped}\\s*["'<]`), `no control in the page says "${words}"`);
  }
});
