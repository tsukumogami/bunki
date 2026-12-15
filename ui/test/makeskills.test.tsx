// The make form's skills box: offered only with shirabe installed, ticked
// by default, sent as skills, and a finished make saying what bunki did to
// the config for it.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { startMake } from "../src/api";
import { EMPTY_FIELDS, MakeFormView, MakeNoticeView, runsSkills, SKILLS_HELP, SKILLS_LABEL } from "../src/MakeForm";
import { afterMakeEnded } from "../src/NewTask";
import type { MakeLast } from "../src/types";

function last(extra: Partial<MakeLast> = {}): MakeLast {
  return { id: "m1", result: "finished", reason: "", sentence: "", detail: "", name: "acme", folder: "/ws/acme", repos: [], ...extra };
}

function view(skillsInstalled: boolean | undefined, fields = EMPTY_FIELDS): string {
  return renderToStaticMarkup(
    <MakeFormView
      fields={fields}
      making={false}
      notice={null}
      onChange={() => {}}
      onBack={() => {}}
      onSubmit={() => {}}
      skillsInstalled={skillsInstalled}
    />,
  );
}

function escaped(s: string): string {
  return s.replaceAll("&", "&amp;").replaceAll("'", "&#x27;").replaceAll('"', "&quot;");
}

test("the skills box shows only with shirabe installed, ticked by default, saying what it does", () => {
  for (const html of [view(undefined), view(false)]) {
    assert.ok(!html.includes('id="make-skills"'), html);
  }
  const html = view(true);
  const box = html.slice(html.indexOf('id="make-skills"') - 40, html.indexOf('id="make-skills"') + 200);
  assert.ok(box.includes('checked=""') && box.includes('aria-describedby="make-skills-help"'), box);
  assert.ok(html.includes(escaped(SKILLS_LABEL)) && html.includes(escaped(SKILLS_HELP)), html);
  assert.ok(SKILLS_HELP.includes("[claude] plugins") && SKILLS_HELP.includes("Untick it"), SKILLS_HELP);
  const unticked = view(true, { ...EMPTY_FIELDS, skills: false });
  const ubox = unticked.slice(unticked.indexOf('id="make-skills"') - 40, unticked.indexOf('id="make-skills"') + 200);
  assert.ok(!ubox.includes('checked=""'), ubox);
  // Fields kept from before the box existed read as ticked.
  assert.equal(runsSkills(EMPTY_FIELDS), true);
  assert.equal(runsSkills({ ...EMPTY_FIELDS, skills: false }), false);
});

test("startMake sends skills only when asked", async () => {
  const bodies: string[] = [];
  const fetchFn = async (_: string, init?: RequestInit) => {
    bodies.push(String(init?.body));
    return new Response(JSON.stringify({ result: "started", id: "m1" }), { status: 200, headers: { "Content-Type": "application/json" } });
  };
  const req = { name: "acme", folder: "/ws/acme", repos: ["host/acme/api.git"], trust: true };
  await startMake(fetchFn, { ...req, skills: true });
  await startMake(fetchFn, { ...req, skills: false });
  assert.deepEqual(bodies, [
    '{"name":"acme","folder":"/ws/acme","repos":["host/acme/api.git"],"trust":true,"skills":true}',
    '{"name":"acme","folder":"/ws/acme","repos":["host/acme/api.git"],"trust":true}',
  ]);
});

test("a finished make that asked for skills says what bunki did, beside trust or alone", () => {
  assert.deepEqual(afterMakeEnded(last({ trust: "added", trust_sentence: "T.", plugin: "added", plugin_sentence: "P." })), {
    mode: "task",
    notice: { kind: "made", trust: "added", sentence: "T.", plugin: "added", pluginSentence: "P." },
  });
  assert.deepEqual(afterMakeEnded(last({ plugin: "failed", plugin_sentence: "No." })), {
    mode: "task",
    notice: { kind: "made", plugin: "failed", pluginSentence: "No." },
  });
  const both = renderToStaticMarkup(<MakeNoticeView notice={{ kind: "made", trust: "added", sentence: "T.", plugin: "failed", pluginSentence: "No." }} />);
  assert.ok(both.includes('role="status"') && both.includes("T."), both);
  assert.ok(both.includes('role="alert"') && both.includes("No."), both);
});
