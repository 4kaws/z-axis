// Package license classifies software licenses so results can be filtered by
// what the user is allowed to do with the code, and credited correctly.
package license

import (
	"fmt"
	"strings"
)

// Kind groups licenses by what they ask of someone who reuses the code.
type Kind string

const (
	PublicDomain Kind = "public-domain" // no conditions (CC0, Unlicense, 0BSD)
	Permissive   Kind = "permissive"    // keep the notice (MIT, BSD, Apache-2.0)
	WeakCopyleft Kind = "weak-copyleft" // changes to the file or library stay open (MPL, LGPL)
	Copyleft     Kind = "copyleft"      // the whole derived work must use the same license (GPL, AGPL)
	ShareAlike   Kind = "share-alike"   // Creative Commons BY-SA, used by Stack Overflow
	None         Kind = "none"          // no license found: all rights reserved
	Unknown      Kind = "unknown"       // a license that could not be identified
)

// License is the license a snippet was published under.
type License struct {
	SPDX string `json:"spdx,omitempty"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	URL  string `json:"url,omitempty"`
}

var kinds = map[string]Kind{
	"CC0-1.0":   PublicDomain,
	"Unlicense": PublicDomain,
	"0BSD":      PublicDomain,
	"MIT-0":     PublicDomain,

	"MIT":                Permissive,
	"BSD-2-Clause":       Permissive,
	"BSD-3-Clause":       Permissive,
	"BSD-3-Clause-Clear": Permissive,
	"Apache-2.0":         Permissive,
	"ISC":                Permissive,
	"Zlib":               Permissive,
	"BSL-1.0":            Permissive,
	"PostgreSQL":         Permissive,
	"Python-2.0":         Permissive,
	"BlueOak-1.0.0":      Permissive,
	"NCSA":               Permissive,
	"UPL-1.0":            Permissive,
	"WTFPL":              Permissive,
	"Artistic-2.0":       Permissive,
	"CC-BY-4.0":          Permissive,

	"MPL-2.0":           WeakCopyleft,
	"LGPL-2.1":          WeakCopyleft,
	"LGPL-2.1-only":     WeakCopyleft,
	"LGPL-2.1-or-later": WeakCopyleft,
	"LGPL-3.0":          WeakCopyleft,
	"LGPL-3.0-only":     WeakCopyleft,
	"LGPL-3.0-or-later": WeakCopyleft,
	"EPL-1.0":           WeakCopyleft,
	"EPL-2.0":           WeakCopyleft,
	"CDDL-1.0":          WeakCopyleft,
	"MS-RL":             WeakCopyleft,

	"GPL-2.0":           Copyleft,
	"GPL-2.0-only":      Copyleft,
	"GPL-2.0-or-later":  Copyleft,
	"GPL-3.0":           Copyleft,
	"GPL-3.0-only":      Copyleft,
	"GPL-3.0-or-later":  Copyleft,
	"AGPL-3.0":          Copyleft,
	"AGPL-3.0-only":     Copyleft,
	"AGPL-3.0-or-later": Copyleft,
	"EUPL-1.2":          Copyleft,
	"OSL-3.0":           Copyleft,

	"CC-BY-SA-2.5": ShareAlike,
	"CC-BY-SA-3.0": ShareAlike,
	"CC-BY-SA-4.0": ShareAlike,
}

// canonical maps a lower-case SPDX id to its canonical spelling.
var canonical = func() map[string]string {
	m := make(map[string]string, len(kinds))
	for id := range kinds {
		m[strings.ToLower(id)] = id
	}
	return m
}()

func lookup(id string) (string, Kind, bool) {
	canon, ok := canonical[strings.ToLower(strings.TrimSpace(id))]
	if !ok {
		return "", Unknown, false
	}
	return canon, kinds[canon], true
}

// NoLicense is what code without any license gets: nobody may reuse it.
func NoLicense() License {
	return License{Name: "No license", Kind: None}
}

// FromSPDX builds a License from an SPDX identifier such as "MIT". name is
// a display name and may be empty. GitHub reports "NOASSERTION" for licenses
// it can't identify.
func FromSPDX(id, name string) License {
	id = strings.TrimSpace(id)
	switch strings.ToUpper(id) {
	case "", "NONE":
		return NoLicense()
	case "NOASSERTION", "OTHER":
		if name == "" {
			name = "Other"
		}
		return License{Name: name, Kind: Unknown}
	}
	canon, kind, ok := lookup(id)
	if !ok {
		if name == "" {
			name = id
		}
		return License{SPDX: id, Name: name, Kind: Unknown}
	}
	if name == "" {
		name = canon
	}
	return License{SPDX: canon, Name: name, Kind: kind, URL: "https://spdx.org/licenses/" + canon + ".html"}
}

// FromStackExchange converts the API's content_license value, such as
// "CC BY-SA 4.0".
func FromStackExchange(s string) License {
	s = strings.TrimSpace(s)
	if s == "" {
		return License{Name: "Unknown", Kind: Unknown}
	}
	l := FromSPDX(strings.ReplaceAll(s, " ", "-"), s)
	if v, ok := strings.CutPrefix(l.SPDX, "CC-BY-SA-"); ok {
		l.URL = "https://creativecommons.org/licenses/by-sa/" + v + "/"
	}
	return l
}

// NeedsCredit reports whether a credit comment should go with the code.
// Public-domain and permissive licenses (MIT, BSD, Apache-2.0...) count as
// free to use, so they don't get one. Strictly, MIT, BSD and Apache ask you
// to keep their notice with "substantial portions" of the code; editors
// let users add credit for them too. Creative Commons BY licenses, Stack
// Overflow's included, make credit the condition of reuse, and code with no
// or an unknown license gets credit so its origin stays traceable.
func (l License) NeedsCredit() bool {
	if strings.HasPrefix(l.SPDX, "CC-BY-") {
		return true
	}
	return l.Kind != PublicDomain && l.Kind != Permissive
}

// Short is the compact label shown in result lists.
func (l License) Short() string {
	switch {
	case l.SPDX != "":
		return l.SPDX
	case l.Kind == None:
		return "none"
	case l.Name != "":
		return l.Name
	}
	return "unknown"
}

// Filter decides which licenses a search may return. The zero Filter
// allows everything.
type Filter struct {
	kinds map[Kind]bool
	ids   map[string]bool // lower-case SPDX ids
}

var allKinds = []Kind{PublicDomain, Permissive, WeakCopyleft, Copyleft, ShareAlike, None, Unknown}

// ParseFilter reads a filter: "any", "permissive" (public domain and
// permissive), "known" (any identified license), a kind such as
// "share-alike", or SPDX ids, comma-separated: "MIT,Apache-2.0,share-alike".
func ParseFilter(s string) (Filter, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "any") {
		return Filter{}, nil
	}
	f := Filter{kinds: map[Kind]bool{}, ids: map[string]bool{}}
	for _, part := range strings.Split(s, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		switch {
		case p == "":
		case p == "any":
			return Filter{}, nil
		case p == "permissive":
			f.kinds[PublicDomain], f.kinds[Permissive] = true, true
		case p == "known":
			for _, k := range []Kind{PublicDomain, Permissive, WeakCopyleft, Copyleft, ShareAlike} {
				f.kinds[k] = true
			}
		case isKind(p):
			f.kinds[Kind(p)] = true
		default:
			canon, _, ok := lookup(p)
			if !ok {
				return Filter{}, fmt.Errorf("unknown license %q: use any, permissive, known, a kind (%s) or an SPDX id like MIT", part, kindList())
			}
			f.ids[strings.ToLower(canon)] = true
		}
	}
	return f, nil
}

func isKind(s string) bool {
	for _, k := range allKinds {
		if string(k) == s {
			return true
		}
	}
	return false
}

func kindList() string {
	names := make([]string, len(allKinds))
	for i, k := range allKinds {
		names[i] = string(k)
	}
	return strings.Join(names, ", ")
}

// Allows reports whether code under l passes the filter.
func (f Filter) Allows(l License) bool {
	if f.kinds == nil && f.ids == nil {
		return true
	}
	if f.kinds[l.Kind] {
		return true
	}
	return l.SPDX != "" && f.ids[strings.ToLower(l.SPDX)]
}
