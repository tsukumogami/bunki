stdout.txt is what niwa printed for `niwa sessions --json`, unedited. That
niwa was built from tsukumogami/niwa main at commit
f506ff840f001b5ac8070afe747540e334097002 (niwa#1173, which added
dispatch_role); `niwa version` read "dev-f506ff840f00". No niwa release
carried dispatch_role when this was recorded: the first one that does is the
minimum niwa for the grouped session tree.

It was run with HOME, XDG_CONFIG_HOME and CLAUDE_CONFIG_DIR pointing into a
scratch directory under /tmp/bunki-niwa-role, whose niwa config registered one
workspace holding eleven session records, each with a Claude Code job entry:

- lead-director and stopped-director, dispatched as director;
- lane-manager, solo-manager and stopped-manager, dispatched as manager;
- lane-unit, solo-manager-unit, lone-worker and stopped-worker, dispatched as
  worker;
- no-role-dispatch, dispatched with no role, which niwa reports as none;
- hook-session, a record niwa dispatch didn't write (no origin, no dispatch
  id), which niwa reports as none.

The names say what the page tests use them for; niwa reads the role only from
the record's dispatch_role, never from a name. Who dispatched whom comes from
niwa's lineage, not from this listing, and whether a session is running from
the harness's status records, so neither is in this output.
