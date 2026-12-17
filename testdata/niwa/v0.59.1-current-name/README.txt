stdout.txt is what niwa 0.59.1 printed for `niwa sessions --json`, unedited.

It was run with HOME, XDG_CONFIG_HOME and CLAUDE_CONFIG_DIR pointing into a
scratch directory under /tmp/bunki-niwa-v0.59.1, whose niwa config registered
one workspace holding four session records:

- report-export, whose Claude Code job entry (jobs/aaaaaaaa/state.json) names
  it "Report export – take 2", as a /rename leaves it;
- flaky-retry, whose job entry keeps the dispatch name;
- gone-task, with no job entry, so niwa reads it as gone and leaves
  current_name out;
- bidi-task, whose job entry name holds U+202E, which niwa's display-text
  cleaning refuses, so it leaves current_name out.

current_name first shipped in niwa v0.57.0.
