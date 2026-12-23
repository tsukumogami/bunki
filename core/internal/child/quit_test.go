package child

import (
	"context"
	"testing"
	"time"
)

// shutdownLimit is api.ShutdownLimit, which TestQuitFitsTheShutdown holds
// Grace and DrainWait to. api can't be imported from inside this package's
// tests without tying the two together.
const shutdownLimit = 3 * time.Second

// It doesn't run beside other tests, whose load would count against its time.
func TestEndAllEndsEveryChildInTime(t *testing.T) {
	children := make([]Child, 4)
	for i := range children {
		c := begin(t, testLaunch(t, "--fake-ignore-close", "--fake-ignore-term"), nil)
		send(t, c, "leave")
		wait(t, c, TurnEnded)
		children[i] = c
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownLimit)
	defer cancel()
	began := time.Now()
	if err := EndAll(ctx, children...); err != nil {
		t.Fatal(err)
	}
	took := time.Since(began)
	if took < Grace || took > shutdownLimit || ctx.Err() != nil {
		t.Errorf("took %v, want %v to %v", took, Grace, shutdownLimit)
	}
	for _, c := range children {
		gone(t, c.(*process))
	}
}
