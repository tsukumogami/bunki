// Command fixturedir lays out the end-to-end fixture (see package fixture)
// under the directory it's given and prints the layout as JSON. The desktop
// app's tests run it to get a fake niwa that lists the fixture's task; the
// JSON also carries the task's name, its session id, the process id of its
// status record, and the lines the hook prints for Allow once and Deny. With
// -items n, the task's conversation is n items long instead (see
// fixture.WriteLongConversation).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/tsukumogami/bunki/core/tools/fixture"
)

func main() {
	items := flag.Int("items", 0, "replace the task's conversation with one of this many items (a positive, even number)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: fixturedir [-items n] <empty directory>")
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	l, err := fixture.Create(flag.Arg(0))
	if err == nil && *items != 0 {
		err = l.WriteLongConversation(*items)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixturedir: %v\n", err)
		os.Exit(1)
	}
	out, err := json.Marshal(struct {
		fixture.Layout
		TaskName   string
		SessionID  string
		FixturePID int
		AllowLine  string
		DenyLine   string
	}{l, fixture.TaskName, fixture.SessionID, fixture.FixturePID, fixture.AllowLine, fixture.DenyLine})
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixturedir: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}
