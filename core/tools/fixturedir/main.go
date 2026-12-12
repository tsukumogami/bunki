// Command fixturedir lays out the end-to-end fixture (see package fixture)
// under the directory it's given and prints the layout as JSON. The desktop
// app's tests run it to get a fake niwa that lists the fixture's task.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/tsukumogami/bunki/core/tools/fixture"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: fixturedir <empty directory>")
		os.Exit(2)
	}
	l, err := fixture.Create(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixturedir: %v\n", err)
		os.Exit(1)
	}
	out, err := json.Marshal(struct {
		fixture.Layout
		TaskName string
	}{l, fixture.TaskName})
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixturedir: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}
