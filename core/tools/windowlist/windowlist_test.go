package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The scratch repositories below hold this repository's own ci.yml and
// package.json files, so a change to their shape that the check can't follow
// fails here too.
const repo = "../../.."

const goSource = `package held

import (
	"os"
	"testing"
)

// TestHeld is about held messages.
func TestHeld(t *testing.T) {
	t.Log("please continue")
	t.Run("a part", func(t *testing.T) {
		t.Skip("not here")
	})
}

func TestOther(t *testing.T) { t.Log("other") }

func TestAlways(t *testing.T) {
	t.Skip("never")
}

func TestRoot(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root")
	}
}

func TestBackwards(t *testing.T) {
	if os.Getenv("BUNKI_CORE_BIN") != "" {
		t.Skip("set")
	}
}

func TestUnset(t *testing.T) {
	if os.Getenv("FIRST") == "" {
		t.Skip("no first")
	}
	if second := os.Getenv("SECOND"); second == "" {
		t.Skip("no second")
	}
}

func Testlower(t *testing.T) {}

func helper(t *testing.T) {}
`

const pageSource = `import { test } from "node:test";

test("a page test", () => {
  ok("please continue");
});

test("one line", () => ok(1));

test("holds \"quotes\"", async (t) => {
  await t.test("part", () => {});
});

for (const what of [
  "a",
]) {
  test(` + "`with ${what} in view`" + `, async () => {
    ok(what);
  });
}

test.skip("left out", () => {
});

test("left out by option", { skip: true }, () => {
});

test("left out in body", (t) => {
  t.skip("never");
});

test("left out sometimes", (t) => {
  if (root()) t.skip("root");
});

test("left out on one line", (t) => t.skip());

test("takes its context apart", async ({ skip }) => {
  skip("never");
});

test("on a condition", { skip: process.platform === "win32" }, () => {
});

test("on a variable", { timeout: 5, skip: process.env["SOME_VARIABLE"] === undefined }, () => {
});

test("held elsewhere", options, () => {
});

test("empty");

if (root()) {
  test("only for root", () => {
  });
}

/*
test("commented out", () => {
});
*/

test("twice", () => {
});

test("twice", () => {
});

test("no end", () => {
  ok(1);
}, 5
);
`

const appSource = `describe("a group", { concurrency: true }, () => {
  test("an app test", async () => {
    ok(1);
  });
});

describe.skip("another", () => {
  test("in a skipped group", () => {
  });
});
`

// scratch makes a repository of the list and the sources above.
func scratch(t *testing.T, list string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{ciFile, "ui/package.json", "desktop/package.json"} {
		write(t, dir, f, ours(t, f))
	}
	write(t, dir, "core/internal/held/held_test.go", goSource)
	write(t, dir, "core/internal/held/held_darwin_test.go", "package held\n\nimport \"testing\"\n\nfunc TestMac(t *testing.T) {}\n")
	write(t, dir, "ui/test/held.test.tsx", pageSource)
	write(t, dir, "ui/test/deeper/held.test.tsx", pageSource)
	write(t, dir, "desktop/test/notify.test.mjs", appSource)
	write(t, dir, "desktop/test/unlisted.test.mjs", appSource)
	write(t, dir, listFile, list)
	return dir
}

func ours(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repo, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	name = filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// change replaces old, which must be there, in a file of the scratch.
func change(t *testing.T, dir, name, old, with string) {
	t.Helper()
	text := read(t, dir, name)
	if !strings.Contains(text, old) {
		t.Fatalf("%s doesn't hold %q", name, old)
	}
	write(t, dir, name, strings.Replace(text, old, with, 1))
}

// proofLine is a test: line whose fingerprint is still to be written.
func proofLine(file, name string) string {
	return "- test: `" + file + "` \"" + name + "\" 000000000000\n"
}

const (
	goFile   = "core/internal/held/held_test.go"
	pageFile = "ui/test/held.test.tsx"
	appFile  = "desktop/test/notify.test.mjs"
	head     = "# The list\n\nHow to change it.\n\n## Acting\n\n"
)

func listOf(id, proofs string) string {
	return head + "### " + id + "\n\nLeave a message for a working session.\n\n" + proofs
}

// expect runs the check and wants its status and, in its output, each text.
func expect(t *testing.T, dir string, refresh bool, status int, texts ...string) string {
	t.Helper()
	var out bytes.Buffer
	if got := run(dir, refresh, &out); got != status {
		t.Fatalf("exit %d, want %d; output:\n%s", got, status, out.String())
	}
	for _, text := range texts {
		if !strings.Contains(out.String(), text) {
			t.Fatalf("the output lacks %q:\n%s", text, out.String())
		}
	}
	return out.String()
}

func TestListThatHolds(t *testing.T) {
	dir := scratch(t, listOf("hold-a-message",
		proofLine(goFile, "TestHeld")+
			proofLine(pageFile, "a page test")+
			proofLine(pageFile, "one line")+
			proofLine(pageFile, `holds \"quotes\"`)+
			proofLine(pageFile, "with ${what} in view")+
			proofLine(appFile, "an app test")+
			"- hand: Hold one. Passes when it's\n  still held.\n")+
		"\n### look-at-it\n\nSee it.\n\n- eye: Nothing else shows it.\n")
	expect(t, dir, false, 1, "window-list.md:11: hold-a-message: the test it rests on has changed")
	expect(t, dir, true, 0, "refreshed hold-a-message: Leave a message")
	before := read(t, dir, listFile)
	expect(t, dir, false, 0, "2 entries and the 6 tests they name hold")
	expect(t, dir, true, 0)
	if read(t, dir, listFile) != before {
		t.Fatal("a refresh with nothing to do changed the list")
	}
}

func TestListFaults(t *testing.T) {
	good := proofLine(goFile, "TestHeld")
	for _, c := range []struct {
		name, list string
		want       []string
	}{
		{"no proof", listOf("a-b", ""), []string{"window-list.md:7: a-b: the entry has no proof"}},
		{"one id twice", listOf("a-b", good) + "\n### a-b\n\nAgain.\n\n" + good, []string{":13: a-b: two entries have this id: the other is at line 7"}},
		{"hand beside eye", listOf("a-b", "- hand: do it\n- eye: look\n"), []string{`:12: a-b: "hand:" and "eye:" stand together`}},
		{"two hands", listOf("a-b", "- hand: do it\n- hand: again\n"), []string{`:12: a-b: a second "hand:" line`}},
		{"short fingerprint", listOf("a-b", "- test: `core/a_test.go` \"TestA\" 12ab\n"), []string{`:11: a-b: the "test:" line doesn't parse`}},
		{"empty hand", listOf("a-b", "- hand:\n"), []string{`:11: a-b: the "hand:" line doesn't parse`}},
		{"another word", listOf("a-b", good+"- note: x\n"), []string{`:12: a-b: a "- " line starts with`}},
		{"indented proof", listOf("a-b", good+" - hand: x\n"), []string{`:12: a-b: an indented "- " line`}},
		{"no wording", head + "### a-b\n\n" + good, []string{":7: a-b: the entry has no wording"}},
		{"text after proofs", listOf("a-b", good+"More.\n"), []string{":12: a-b: text after the proof lines"}},
		{"bad id", listOf("A_b", good), []string{`the entry's id "A_b" isn't`}},
		{"deeper heading", listOf("a-b", good+"\n#### More\n"), []string{"a heading that is no title"}},
		{"proof outside an entry", head + good, []string{":7: a proof line outside any entry"}},
		{"no entry", head, []string{"the list has no entry"}},
		{"two faults", listOf("a-b", "") + "\n### c-d\n\nMore.\n\n- hand: x\n- eye: y\n", []string{"a-b: the entry has no proof", `c-d: "hand:" and "eye:"`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			expect(t, scratch(t, c.list), false, 1, c.want...)
		})
	}
}

// Each of these is wrong whatever the fingerprint says, so -refresh, which
// writes the right one, still fails.
func TestTestFaults(t *testing.T) {
	for _, c := range []struct{ name, file, test, want string }{
		{"no such file", "core/internal/held/gone_test.go", "TestHeld", "can't be found"},
		{"no such Go test", goFile, "TestGone", "can't be found"},
		{"no such page test", pageFile, "gone", "can't be found"},
		{"commented out", pageFile, "commented out", "can't be found"},
		{"two of the name", pageFile, "twice", "more than one test"},
		{"no end", pageFile, "no end", "the test's end can't be found"},
		{"absolute path", "/etc/passwd", "x", "the path is refused"},
		{"path with ..", "core/../go.mod", "x", "the path is refused"},
		{"path elsewhere", "scripts/x_test.go", "TestX", "the path is refused"},
		{"Go, always skipped", goFile, "TestAlways", "always skipped"},
		{"Go, another condition", goFile, "TestRoot", "a condition the check can't settle"},
		{"Go, skipped when set", goFile, "TestBackwards", "a condition the check can't settle"},
		{"Go, not a test", goFile, "Testlower", "go test doesn't run it"},
		{"Go, a helper", goFile, "helper", "go test doesn't run it"},
		{"Go, macOS alone", "core/internal/held/held_darwin_test.go", "TestMac", "no step of .github/workflows/ci.yml runs it"},
		{"test.skip", pageFile, "left out", "always skipped"},
		{"skip: true", pageFile, "left out by option", "always skipped"},
		{"t.skip", pageFile, "left out in body", "always skipped"},
		{"t.skip on the test's one line", pageFile, "left out on one line", "always skipped"},
		{"a context taken apart", pageFile, "takes its context apart", "give the context a name"},
		{"Go, variables no step sets", goFile, "TestUnset", "it needs FIRST and SECOND set"},
		{"t.skip in an if", pageFile, "left out sometimes", "may be skipped"},
		{"another condition", pageFile, "on a condition", "may be skipped"},
		{"a variable no step sets", pageFile, "on a variable", "it needs SOME_VARIABLE set"},
		{"options elsewhere", pageFile, "held elsewhere", "may be skipped"},
		{"no body", pageFile, "empty", "has no body"},
		{"inside an if", pageFile, "only for root", "may leave it out"},
		{"a skipped describe", appFile, "in a skipped group", "always skipped"},
		{"a page test in a subfolder", "ui/test/deeper/held.test.tsx", "a page test", "runs it: looked for npm test"},
		{"an app test no script names", "desktop/test/unlisted.test.mjs", "an app test", "runs it: looked for its file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := scratch(t, listOf("a-b", proofLine(c.file, c.test)))
			at := `window-list.md:11: a-b: ` + c.file + ` "` + c.test + `": `
			expect(t, dir, false, 1, at, c.want)
			expect(t, dir, true, 1, at, c.want)
		})
	}
}

func TestSymlinkOutOfTheRepository(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "x_test.go")
	if err := os.WriteFile(outside, []byte(goSource), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := scratch(t, listOf("a-b", proofLine("core/x_test.go", "TestHeld")))
	if err := os.Symlink(outside, filepath.Join(dir, "core/x_test.go")); err != nil {
		t.Fatal(err)
	}
	expect(t, dir, true, 1, "its file can't be read")
}

// settled is a scratch whose fingerprints are already right.
func settled(t *testing.T, proofs string) string {
	t.Helper()
	dir := scratch(t, listOf("hold-a-message", proofs))
	expect(t, dir, true, 0)
	expect(t, dir, false, 0)
	return dir
}

func TestAChangedTest(t *testing.T) {
	for _, c := range []struct{ name, file, test string }{
		{"Go", goFile, "TestHeld"},
		{"page", pageFile, "a page test"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := settled(t, proofLine(c.file, c.test)+"- hand: Hold one.\n")
			before := read(t, dir, listFile)
			change(t, dir, c.file, "please continue", "please go on")
			expect(t, dir, false, 1,
				"docs/window-list.md:11: hold-a-message: the test it rests on has changed",
				"what a person can do: Leave a message for a working session.",
				"test: "+c.file+` "`+c.test+`"`,
				"If a person can still do exactly that, run:\n    go run ./core/tools/windowlist -refresh\n",
				"If what they can do has changed, first reword the entry",
			)
			expect(t, dir, true, 0, "refreshed hold-a-message: Leave a message for a working session.")
			expect(t, dir, false, 0)
			after := read(t, dir, listFile)
			digits := regexp.MustCompile(`[0-9a-f]{12}\n`)
			if after == before || digits.ReplaceAllString(after, "") != digits.ReplaceAllString(before, "") {
				t.Fatalf("the refresh changed more than the fingerprint:\n%s", after)
			}
		})
	}
}

func TestChangesThatPass(t *testing.T) {
	dir := settled(t, proofLine(goFile, "TestHeld")+proofLine(pageFile, "a page test"))
	change(t, dir, goFile, `t.Log("other")`, `t.Log("another")`)
	change(t, dir, goFile, "is about held messages", "holds a message")
	change(t, dir, pageFile, "ok(1)", "ok(2)")
	expect(t, dir, false, 0)
}

func TestRefreshLeavesOtherFaults(t *testing.T) {
	dir := scratch(t, listOf("a-b", proofLine(goFile, "TestHeld")+proofLine(goFile, "TestGone")))
	expect(t, dir, true, 1, "refreshed a-b", `"TestGone": the test can't be found`)
	out := expect(t, dir, false, 1, "TestGone")
	if strings.Contains(out, "TestHeld") {
		t.Fatalf("the found test wasn't refreshed:\n%s", out)
	}
}

// A renamed test's message says what to do about a rename, since a refresh
// alone doesn't find the test again.
func TestARenamedTest(t *testing.T) {
	for _, c := range []struct{ name, file, test, old, with string }{
		{"Go", goFile, "TestHeld", "func TestHeld(", "func TestHeldNow("},
		{"page", pageFile, "a page test", `test("a page test"`, `test("a page test now"`},
		{"app", appFile, "an app test", `test("an app test"`, `test("an app test now"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := settled(t, proofLine(c.file, c.test))
			change(t, dir, c.file, c.old, c.with)
			for _, refresh := range []bool{false, true} {
				expect(t, dir, refresh, 1,
					`hold-a-message: `+c.file+` "`+c.test+`": the test can't be found`,
					`If it was renamed, change the name on the entry's "test:" line in docs/window-list.md, then run: go run ./core/tools/windowlist -refresh`,
				)
			}
		})
	}
	t.Run("the file", func(t *testing.T) {
		dir := scratch(t, listOf("a-b", proofLine("ui/test/gone.test.tsx", "a page test")))
		expect(t, dir, false, 1, `there's no such file. If it was renamed, change the path on the entry's "test:" line`)
	})
}

// A refresh doesn't settle a skip, so a newly skipped test's message doesn't
// advise one. Once the skip is gone, a test that changed gets the advice.
func TestANewlySkippedTest(t *testing.T) {
	for _, c := range []struct{ name, file, test, old, with, want string }{
		{"Go", goFile, "TestHeld", `t.Log("please continue")`, `t.Skip("please continue")`, "the test is always skipped"},
		{"Go, on a variable", goFile, "TestHeld", `t.Log("please continue")`, `if os.Getenv("X") == "" {
		t.Skip("no x")
	}`, "it needs X set"},
		{"page", pageFile, "a page test", `test("a page test"`, `test.skip("a page test"`, "the test is always skipped"},
		{"app", appFile, "an app test", `test("an app test", async () => {`, `test("an app test", { skip: true }, async () => {`, "the test is always skipped"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := settled(t, proofLine(c.file, c.test))
			change(t, dir, c.file, c.old, c.with)
			out := expect(t, dir, false, 1, `hold-a-message: `+c.file+` "`+c.test+`": `, c.want)
			if strings.Contains(out, "has changed") || strings.Contains(out, "-refresh") {
				t.Fatalf("the message advises a refresh:\n%s", out)
			}
			expect(t, dir, true, 1, c.want)
			change(t, dir, c.file, c.with, c.old)
			expect(t, dir, false, 1, "the test it rests on has changed", refreshCommand)
		})
	}
}

// A command whose failure is lost doesn't count, and the message says so: on
// its own, and when the one other step that runs the test leaves out a
// variable the test needs.
func TestACommandThatDoesntCount(t *testing.T) {
	const e2e = "core/cmd/bunki-core/e2e_test.go"
	const says = "a command that is piped, sent to the background or followed by || doesn't count"
	for _, after := range []string{" | tee log", " &", " || true"} {
		t.Run(after, func(t *testing.T) {
			dir := settled(t, proofLine(pageFile, "a page test"))
			change(t, dir, ciFile, "        run: npm test\n", "        run: npm test"+after+"\n")
			expect(t, dir, false, 1, "no step of .github/workflows/ci.yml runs it: looked for npm test", says)

			dir = scratch(t, listOf("a-b", proofLine(e2e, "TestEndToEnd")))
			write(t, dir, e2e, ours(t, e2e))
			expect(t, dir, true, 0)
			change(t, dir, ciFile, "go test -run TestEndToEnd -v ./core/cmd/bunki-core", "go test -run TestEndToEnd -v ./core/cmd/bunki-core"+after)
			expect(t, dir, false, 1, "it needs BUNKI_CORE_BIN set", says)
		})
	}
}

// The repository's own end-to-end tests skip unless BUNKI_CORE_BIN is set,
// which the step running them does.
func TestStepsThatRunATest(t *testing.T) {
	const e2e = "core/cmd/bunki-core/e2e_test.go"
	const rail = "ui/test/rail.test.tsx"
	const endToEnd = `BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" go test -run TestEndToEnd -v`
	start := func(t *testing.T) string {
		dir := scratch(t, listOf("a-b", proofLine(e2e, "TestEndToEnd")+proofLine(pageFile, "a page test")+proofLine(appFile, "an app test")))
		write(t, dir, e2e, ours(t, e2e))
		expect(t, dir, true, 0)
		return dir
	}
	for _, c := range []struct{ name, file, old, with, want string }{
		{"the variable is gone", ciFile, endToEnd, `go test -run TestEndToEnd -v`, "it needs BUNKI_CORE_BIN set"},
		{"the variable moved to env", ciFile, "          BUNKI_E2E_STRACE: ${{", "          BUNKI_CORE_BIN: x\n          BUNKI_E2E_STRACE: ${{", ""},
		{"the pattern matches another", ciFile, endToEnd, `BUNKI_CORE_BIN=x go test -run TestEndToEndTerminalSession -v`, "it needs BUNKI_CORE_BIN set"},
		{"the pattern matches another, and the message says a pattern has to match", ciFile, endToEnd, `BUNKI_CORE_BIN=x go test -run TestEndToEndTerminalSession -v`, "looked for a go test in the job \"core\" whose packages hold ./core/cmd/bunki-core, whose -run pattern, if it has one, matches"},
		{"the step is commented out", ciFile, "        run: npm test\n", "        run: |\n          # npm test\n          true\n", `a page test": no step`},
		{"the step's failure is dropped", ciFile, "        run: npm test\n", "        run: npm test || true\n", `a page test": no step`},
		{"the step's failure is lost in a pipe", ciFile, "        run: npm test\n", "        run: npm test | tee out.txt\n", `a page test": no step`},
		{"the step doesn't wait for it", ciFile, "        run: npm test\n", "        run: npm test &\n", `a page test": no step`},
		{"the step has a condition", ciFile, "        run: npm test\n", "        if: github.actor == 'x'\n        run: npm test\n", `a page test": no step`},
		{"the step has a condition, and the message says that counts", ciFile, "        run: npm test\n", "        if: github.actor == 'x'\n        run: npm test\n", "nor does a step with continue-on-error, an if: other than"},
		{"the job has a condition", ciFile, "  ui:\n", "  ui:\n    if: github.actor == 'x'\n", `the job "ui" has if:`},
		{"the job never runs", ciFile, "  ui:\n", "  ui:\n    if: false\n", `the job "ui" has if: false`},
		{"the job's failure is dropped", ciFile, "  ui:\n", "  ui:\n    continue-on-error: true\n", `the job "ui" has continue-on-error: true`},
		{"the job's failure counts", ciFile, "  ui:\n", "  ui:\n    continue-on-error: false\n", ""},
		{"the job it needs has a condition", ciFile, "  page:\n", "  page:\n    if: github.actor == 'x'\n", `the job "core" needs "page", and the job "page" has if: github.actor == 'x'`},
		{"the job needs one that isn't there", ciFile, "  ui:\n", "  ui:\n    needs: gone\n", `the job "ui" needs "gone", which can't be read`},
		{"the job needs one that needs it", ciFile, "  page:\n", "  page:\n    needs: [skeleton, core]\n", `the job "page" needs "core", which waits for it`},
		{"the job needs one that always runs", ciFile, "  ui:\n", "  ui:\n    needs: skeleton\n", ""},
		{"the app's tests are picked by name", "desktop/package.json", "--test test/icon.test.mjs", "--test --test-name-pattern=icon test/icon.test.mjs", `an app test": no step`},
		{"the page's script drops the failure", "ui/package.json", "node scripts/test.mjs", "node scripts/test.mjs || true", `a page test": no step`},
		{"the page's script runs something else", "ui/package.json", "node scripts/test.mjs", "true", `a page test": no step`},
		{"the app's file is dropped", "desktop/package.json", " test/notify.test.mjs", "", `an app test": no step`},
		{"no such job", ciFile, "  desktop:\n", "  app:\n", `looked for a job "desktop"`},
		{"no jobs", ciFile, "\njobs:\n", "\nwork:\n", `looked for a line "jobs:"`},
		{"steps of another shape", ciFile, "    steps: &core-steps\n", "    steps: *other\n    more:\n", `looked for the steps of the job "core"`},
		{"no scripts", "ui/package.json", `"scripts"`, `"other"`, `looked for an object "scripts"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := start(t)
			change(t, dir, c.file, c.old, c.with)
			if c.want == "" {
				expect(t, dir, false, 0)
				return
			}
			expect(t, dir, false, 1, c.want)
		})
	}
	t.Run("a job two steps back has a condition", func(t *testing.T) {
		dir := start(t)
		change(t, dir, ciFile, "  page:\n", "  page:\n    needs:\n      - skeleton\n")
		expect(t, dir, false, 0)
		change(t, dir, ciFile, "  skeleton:\n", "  skeleton:\n    if: false\n")
		expect(t, dir, false, 1, `the job "core" needs "page", and the job "page" needs "skeleton", and the job "skeleton" has if: false`)
	})
	t.Run("a page test on a variable only a piped run sets", func(t *testing.T) {
		dir := scratch(t, listOf("a-b", proofLine(rail, "the rail draws the end-to-end task list's gone session last, as Session gone, and out of the band")))
		write(t, dir, rail, ours(t, rail))
		expect(t, dir, true, 1, "it needs BUNKI_TASK_LIST_DOC set")
	})
}

// The repository's own ci.yml runs this check in a job that waits for no
// other. On a pull request that took the step out nothing would run the check,
// so this test, which the core job runs, is what notices.
func TestTheStepThatRunsThisCheck(t *testing.T) {
	const (
		step = "      - name: Window list\n        run: go run ./core/tools/windowlist\n"
		job  = "  snapshot:\n"
	)
	cut := func(ci string) string { return strings.Replace(ci, step, "", 1) }
	// before puts the step ahead of the last step above it that uses action.
	before := func(action string) func(string) string {
		return func(ci string) string {
			at := strings.LastIndex(ci[:strings.Index(ci, step)], "      - uses: "+action+"@")
			if at < 0 {
				t.Fatalf("no step above the check uses %s", action)
			}
			return ci[:at] + step + "\n" + cut(ci[at:])
		}
	}
	with := func(old, new string) func(string) string {
		return func(ci string) string { return strings.Replace(ci, old, new, 1) }
	}
	for _, c := range []struct {
		name string
		edit func(string) string
		want string
	}{
		{"as it is", nil, ""},
		{"taken out", cut, "no job whose steps can be read has a step of that name"},
		{"renamed", with("- name: Window list\n", "- name: The list\n"), "no job whose steps can be read has a step of that name"},
		{"commented out", with(step, "      # - name: Window list\n      #   run: go run ./core/tools/windowlist\n"), "no job whose steps can be read has a step of that name"},
		{"another command", with(step, "      - name: Window list\n        run: go run ./core/tools/windowlist || true\n"), `it runs "go run ./core/tools/windowlist || true"`},
		{"a refresh in its place", with(step, "      - name: Window list\n        run: go run ./core/tools/windowlist -refresh\n"), `it runs "go run ./core/tools/windowlist -refresh"`},
		{"a condition", with(step, step+"        if: runner.os == 'Linux'\n"), "it has if: runner.os == 'Linux'"},
		{"its failure dropped", with(step, step+"        continue-on-error: true\n"), "it has continue-on-error: true"},
		{"another folder", with(step, step+"        working-directory: ui\n"), "it has working-directory: ui"},
		{"another shell", with(step, step+"        shell: \"bash {0} || true\"\n"), "it has shell: bash {0} || true"},
		{"another shell for its job", with(job, job+"    defaults:\n      run:\n        shell: \"true {0}\"\n"), `the defaults of its job "snapshot" have shell: "true `},
		{"another shell for its job, in braces", with(job, job+"    defaults: { run: { shell: sh } }\n"), `the defaults of its job "snapshot" have shell: sh`},
		{"another shell for the workflow", with("\njobs:\n", "\ndefaults:\n  run:\n    shell: sh\n\njobs:\n"), "the workflow's defaults have shell: sh"},
		{"another shell for its job, its key in quotes", with(job, job+"    defaults:\n      run:\n        \"shell\": sh\n"), `the defaults of its job "snapshot" have "shell": sh`},
		{"another shell for the workflow, its defaults in quotes", with("\njobs:\n", "\n\"defaults\":\n  run:\n    shell: sh\n\njobs:\n"), "the workflow's defaults have shell: sh"},
		{"its job waits for another", with(job, job+"    needs: ui\n"), `its job "snapshot" has needs: ui`},
		{"its job waits for a list", with(job, job+"    needs:\n      - ui\n"), `its job "snapshot" has needs:`},
		{"its job has a condition", with(job, job+"    if: github.ref == 'refs/heads/main'\n"), `its job "snapshot" has if:`},
		{"its job's failure is dropped", with(job, job+"    continue-on-error: true\n"), `its job "snapshot" has continue-on-error: true`},
		{"before Go is set up", before("actions/setup-go"), `no step before it in the job "snapshot" uses actions/setup-go`},
		{"before the checkout", before("actions/checkout"), `no step before it in the job "snapshot" uses actions/checkout`},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := settled(t, proofLine(goFile, "TestHeld"))
			if c.edit == nil {
				return
			}
			ci := read(t, dir, ciFile)
			edited := c.edit(ci)
			if edited == ci {
				t.Fatal("ci.yml lacks what this case changes")
			}
			write(t, dir, ciFile, edited)
			expect(t, dir, false, 1, `.github/workflows/ci.yml: a step named "Window list" has to run`, c.want)
		})
	}
}

// Every test of the page and the app that can be named has an end the reader
// finds, so listing one never needs its file reformatted.
func TestEveryPageAndAppTestHasAnEnd(t *testing.T) {
	var files []string
	for _, glob := range []string{"ui/test/*.test.ts", "ui/test/*.test.tsx", "desktop/test/*.test.mjs"} {
		some, err := filepath.Glob(filepath.Join(repo, glob))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, some...)
	}
	tests := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(b), "\n")
		for i := range lines {
			d, ok := parseDecl(lines, i)
			if !ok || d.word != "test" {
				continue
			}
			tests++
			if _, ok := endOfTest(lines, d); !ok {
				t.Errorf("%s:%d: no end found for %q", f, i+1, d.name)
			}
		}
	}
	if tests < 500 {
		t.Errorf("found only %d tests under ui/test and desktop/test", tests)
	}
}

func TestEndOfTest(t *testing.T) {
	for _, c := range []struct {
		name, src string
		end       int // 0-based, or -1 for none
	}{
		{"a template opened at a line's end", "test(\"x\", () => {\n  const s = `\nif true; then\n}\n`;\n  ok(s);\n});\n", 6},
		{"one opened at a line's start", "test(\"x\", () => {\n  write(\n`one\n});\ntwo`);\n});\n", 5},
		{"one opened on the test's own line", "test(\"x\", () => { const s = `\n});\n`;\n});\n", 3},
		{"one closed and another opened on a line", "test(\"x\", () => {\n  const s = [`\na`, `\n});\n`];\n});\n", 5},
		{"one with an escaped backtick", "test(\"x\", () => {\n  const s = `\n\\`\n});\n`;\n});\n", 5},
		{"a backtick in a string and a comment", "test(\"x\", () => {\n  ok(\"`\"); // a ` here\n});\ntest(\"y\", () => {\n});\n", 2},
		{"a template never closed", "test(\"x\", () => {\n  const s = `\n});\n", -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			lines := strings.Split(c.src, "\n")
			d, ok := parseDecl(lines, 0)
			if !ok {
				t.Fatal("the test's line wasn't read")
			}
			end, ok := endOfTest(lines, d)
			if ok != (c.end >= 0) || ok && end != c.end {
				t.Fatalf("the end reads as line %d, %v; want %d", end, ok, c.end)
			}
		})
	}
}

// A go test counts for ./core/x only when it surely runs all of TestHeld.
func TestReadGoTest(t *testing.T) {
	for line, want := range map[string]bool{
		"go test ./core/x": true,
		"go test -v -race -count=1 -p 2 -timeout 5m ./...": true,
		"go test -run 'TestHeld|TestOther' ./core/x":       true,
		"go test -run TestOther ./core/x":                  false,
		"go test -run TestHeld/part ./core/x":              false,
		"go test -run 'TestHeld|TestX/a' ./core/x":         false,
		"go test -run 'Test(' ./core/x":                    false,
		"go test -count=0 ./core/x":                        false,
		"go test -short ./core/x":                          false,
		"go test ./core/x -run":                            false,
		"go test ./core/y":                                 false,
		"go vet ./core/x":                                  false,
	} {
		g, ok := readGoTest(commands(line)[0])
		if got := ok && g.covers("core/x") && (g.run == nil || g.run.MatchString("TestHeld")); got != want {
			t.Errorf("%s: read as running TestHeld: %v, want %v", line, got, want)
		}
	}
}

func TestCommands(t *testing.T) {
	var got []string
	for _, c := range commands("A=1 B=\"x y\" go test -run 'a|b' ./x # npm test\nxvfb-run -s \"-screen 0\" sh -c 'openbox & npm run test:installed'\nfoo | tee x\nnpm test || true\nbar 2>&1 && baz\n") {
		got = append(got, strings.Join(c.words, " "))
		if c.words[0] == "go" && (c.env["A"] != "1" || c.env["B"] != "x y") {
			t.Errorf("the variables read as %v", c.env)
		}
	}
	want := []string{"go test -run a|b ./x", "xvfb-run -s -screen 0 sh -c openbox & npm run test:installed", "npm run test:installed", "tee x", "true", "bar 2>&1", "baz"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("read %q, want %q", got, want)
	}
}
