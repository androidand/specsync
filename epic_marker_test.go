package specsync

import "testing"

func TestHasEpicMarkerOnlyMatchesTheLeadingComment(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"leading marker", "<!-- specsync:change=epic:billing -->\n\n# Billing", true},
		{"leading marker after blank lines", "\n\n  <!-- specsync:change=epic:billing -->\nbody", true},
		{"mentioned in prose", "Epics carry a specsync:change=epic: marker at the top.", false},
		{"mentioned in a code span", "# Issue types\n\nRead `specsync:change=epic:` too.", false},
		{"full comment quoted later in the body", "# Notes\n\n<!-- specsync:change=epic:billing -->", false},
		{"a change marker, not an epic", "<!-- specsync:change=billing -->\nbody", false},
		{"empty", "", false},
	}
	for _, c := range cases {
		if got := hasEpicMarker(c.body); got != c.want {
			t.Errorf("%s: hasEpicMarker = %v, want %v", c.name, got, c.want)
		}
	}
}
