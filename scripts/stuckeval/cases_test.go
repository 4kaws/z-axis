package main

import (
	"regexp"
	"strings"
	"testing"

	"zaxis/internal/lang"
)

func TestCasesAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range append(append([]evalCase{}, cases...), heldout...) {
		if seen[c.Name] {
			t.Errorf("%s: two cases with this name", c.Name)
		}
		seen[c.Name] = true
		if n := strings.Count(c.Code, "‸"); n != 1 {
			t.Errorf("%s: %d cursor marks, want 1", c.Name, n)
		}
		if _, err := regexp.Compile(c.Good); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
		if _, ok := lang.Lookup(c.Lang); !ok {
			t.Errorf("%s: unknown language %q", c.Name, c.Lang)
		}
		if c.Question == "" {
			t.Errorf("%s: no question", c.Name)
		}
	}
	if len(heldout) == 0 || len(cases) == 0 {
		t.Error("no cases")
	}
}
