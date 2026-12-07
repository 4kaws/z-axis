package license

import "testing"

func TestFromSPDX(t *testing.T) {
	cases := []struct {
		id, name string
		want     Kind
		short    string
	}{
		{"MIT", "", Permissive, "MIT"},
		{"mit", "", Permissive, "MIT"},
		{"Apache-2.0", "Apache License 2.0", Permissive, "Apache-2.0"},
		{"GPL-3.0", "", Copyleft, "GPL-3.0"},
		{"MPL-2.0", "", WeakCopyleft, "MPL-2.0"},
		{"CC0-1.0", "", PublicDomain, "CC0-1.0"},
		{"NOASSERTION", "Other", Unknown, "Other"},
		{"", "", None, "none"},
		{"Made-Up-1.0", "", Unknown, "Made-Up-1.0"},
	}
	for _, c := range cases {
		got := FromSPDX(c.id, c.name)
		if got.Kind != c.want || got.Short() != c.short {
			t.Errorf("FromSPDX(%q) = %+v (short %q), want kind %s short %q", c.id, got, got.Short(), c.want, c.short)
		}
	}
}

func TestFromStackExchange(t *testing.T) {
	l := FromStackExchange("CC BY-SA 4.0")
	if l.SPDX != "CC-BY-SA-4.0" || l.Kind != ShareAlike {
		t.Fatalf("got %+v", l)
	}
	if l.URL != "https://creativecommons.org/licenses/by-sa/4.0/" {
		t.Errorf("url = %q", l.URL)
	}
	if FromStackExchange("").Kind != Unknown {
		t.Error("empty license should be unknown")
	}
}

func TestNeedsCredit(t *testing.T) {
	free := []License{FromSPDX("MIT", ""), FromSPDX("Apache-2.0", ""), FromSPDX("CC0-1.0", ""), FromSPDX("0BSD", "")}
	credit := []License{FromStackExchange("CC BY-SA 4.0"), FromSPDX("CC-BY-4.0", ""), FromSPDX("GPL-3.0", ""),
		FromSPDX("MPL-2.0", ""), NoLicense(), FromSPDX("NOASSERTION", "")}
	for _, l := range free {
		if l.NeedsCredit() {
			t.Errorf("%s is free to use; no credit comment expected", l.Short())
		}
	}
	for _, l := range credit {
		if !l.NeedsCredit() {
			t.Errorf("%s should keep its credit comment", l.Short())
		}
	}
}

func TestFilter(t *testing.T) {
	mit := FromSPDX("MIT", "")
	gpl := FromSPDX("GPL-3.0", "")
	so := FromStackExchange("CC BY-SA 4.0")
	none := NoLicense()
	cc0 := FromSPDX("CC0-1.0", "")

	cases := []struct {
		filter string
		allow  map[string]bool
	}{
		{"any", map[string]bool{"mit": true, "gpl": true, "so": true, "none": true, "cc0": true}},
		{"", map[string]bool{"mit": true, "gpl": true, "so": true, "none": true, "cc0": true}},
		{"permissive", map[string]bool{"mit": true, "cc0": true}},
		{"known", map[string]bool{"mit": true, "gpl": true, "so": true, "cc0": true}},
		{"share-alike", map[string]bool{"so": true}},
		{"mit, gpl-3.0", map[string]bool{"mit": true, "gpl": true}},
		{"MIT,share-alike", map[string]bool{"mit": true, "so": true}},
	}
	licenses := map[string]License{"mit": mit, "gpl": gpl, "so": so, "none": none, "cc0": cc0}
	for _, c := range cases {
		f, err := ParseFilter(c.filter)
		if err != nil {
			t.Fatalf("ParseFilter(%q): %v", c.filter, err)
		}
		for name, l := range licenses {
			if got := f.Allows(l); got != c.allow[name] {
				t.Errorf("filter %q allows %s = %v, want %v", c.filter, name, got, c.allow[name])
			}
		}
	}

	if _, err := ParseFilter("permisive"); err == nil {
		t.Error("a typo should be an error, not a filter that hides everything")
	}
}
