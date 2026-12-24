package child

import (
	"slices"
	"testing"
)

func TestParseArgs(t *testing.T) {
	t.Parallel()
	whole := "\x02\x00\x00\x00/bin/claude\x00\x00\x00claude\x00--resume\x00HOME=/x\x00"
	if program, args := parseArgs([]byte(whole)); program != "/bin/claude" || !slices.Equal(args, []string{"claude", "--resume"}) {
		t.Errorf("read %q %q", program, args)
	}
	for _, raw := range []string{"", "\x02\x00", "\x02\x00\x00\x00/bin/cla", "\x02\x00\x00\x00/bin/claude\x00\x00claude\x00--res", "\xff\xff\xff\xff/bin/claude\x00claude\x00"} {
		if program, args := parseArgs([]byte(raw)); program != "" || args != nil {
			t.Errorf("%q reads as %q %q", raw, program, args)
		}
	}
}
