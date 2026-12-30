package needs

import "testing"

// A listing that names nobody was read, and one out of shape wasn't, though RanIn
// finds no folder in either.
func TestAListingOutOfShapeIsNotRead(t *testing.T) {
	for listing, want := range map[string]bool{
		`{"sessions":[]}`: true,
		`{"sessions":[{"id":"b","execution_dir":"/x"}]}`: true,
		`{"sessions":[{"id":"a"}]}`:                      true,
		`{"sessions":[{"id":"b"},{}]}`:                   false,
		`{"sessions":[{"id":"b"}`:                        false,
		`{"sessions":null}`:                              false,
		`{}`:                                             false,
		``:                                               false,
	} {
		if got := ListingRead([]byte(listing)); got != want {
			t.Errorf("%s is read: %v, want %v", listing, got, want)
		}
		if folder := RanIn([]byte(listing), "a"); folder != "" {
			t.Errorf("%s has a in %q, want in none", listing, folder)
		}
	}
}
