// Package htmlcode pulls code blocks out of HTML pages, exactly as shown.
package htmlcode

import (
	"html"
	"regexp"
	"strings"
)

var (
	pre    = regexp.MustCompile(`(?is)<pre\b([^>]*)>(.*?)</pre>`)
	inner  = regexp.MustCompile(`(?is)^\s*<code\b([^>]*)>`)
	label  = regexp.MustCompile(`(?i)(?:\blang(?:uage)?-|\bhighlight-(?:source-)?|\bbrush:\s*|data-lang(?:uage)?\s*=\s*["']|\blang\s*=\s*["'])([a-z0-9+#]+)`)
	br     = regexp.MustCompile(`(?i)<br\s*/?>`)
	anyTag = regexp.MustCompile(`<[^>]+>`)
	title  = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
)

// Block is one code block and the language the page labelled it with
// ("py", "cpp", "language-python" gives "python"), or "" when it has none.
// Before and After are the page's own words just before and after the
// block (see Prose).
type Block struct {
	Code   string
	Label  string
	Before string
	After  string
}

// Blocks returns the <pre> blocks of an HTML page as plain text, skipping
// empty blocks and blocks longer than maxLines (0 means no limit).
func Blocks(page string, maxLines int) []string {
	var out []string
	for _, b := range LabeledBlocks(page, maxLines) {
		out = append(out, b.Code)
	}
	return out
}

// LabeledBlocks is Blocks with each block's language label, read from the
// <pre> tag, the <code> tag inside it, or the wrapper just before it
// (Sphinx writes <div class="highlight-python3"><pre>).
func LabeledBlocks(page string, maxLines int) []Block {
	var out []Block
	prevEnd := 0
	matches := pre.FindAllStringSubmatchIndex(page, -1)
	for i, m := range matches {
		next := len(page)
		if i+1 < len(matches) {
			next = matches[i+1][0]
		}
		before, after := page[prevEnd:m[0]], page[m[1]:next]
		attrs, body := page[m[2]:m[3]], page[m[4]:m[5]]
		name := firstLabel(attrs)
		if c := inner.FindStringSubmatch(body); name == "" && c != nil {
			name = firstLabel(c[1])
		}
		if name == "" {
			from := max(prevEnd, m[0]-400)
			if ls := label.FindAllStringSubmatch(page[from:m[0]], -1); len(ls) > 0 {
				name = ls[len(ls)-1][1]
			}
		}
		prevEnd = m[1]

		// Strip tags first, then unescape, so "&lt;div&gt;" in code survives.
		code := br.ReplaceAllString(body, "\n")
		code = html.UnescapeString(anyTag.ReplaceAllString(code, ""))
		code = strings.ReplaceAll(code, "\r\n", "\n")
		code = strings.TrimRight(strings.TrimLeft(code, "\n"), " \t\n")
		if strings.TrimSpace(code) == "" {
			continue
		}
		if maxLines > 0 && strings.Count(code, "\n")+1 > maxLines {
			continue
		}
		out = append(out, Block{
			Code:   code,
			Label:  strings.ToLower(name),
			Before: Last(Prose(before), 400),
			After:  First(Prose(after), 300),
		})
	}
	return out
}

var (
	// Parts of a page that are never the author's explanation.
	noise = func() *regexp.Regexp {
		var alts []string
		for _, t := range []string{"head", "title", "script", "style", "nav", "header", "footer", "aside", "form", "button", "select", "noscript", "svg", "template", "figure"} {
			alts = append(alts, `<`+t+`\b.*?</`+t+`\s*>`)
		}
		return regexp.MustCompile(`(?is)<!--.*?-->|` + strings.Join(alts, "|"))
	}()
	breaks     = regexp.MustCompile(`(?i)</?(?:p|div|li|ul|ol|dl|dd|dt|h[1-6]|blockquote|table|tr|td|th|section|article|main|hr|pre)\b[^>]*>|<br\s*/?>`)
	inlineCode = regexp.MustCompile("(?is)<code\\b[^>]*>(.*?)</code>")
	listItem   = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	sentence   = regexp.MustCompile(`[.!?:;](?:["')\]]*)\s+`)
	// Words around code blocks that belong to the page, not the author.
	chrome = regexp.MustCompile(`(?i)^(?:copy(?: code| to clipboard)?|copied!?|run(?: code)?|try it(?: yourself)?\W*|edit(?: this code)?|open in .*|show (?:more|less)|output:?|example:?|result:?|advertisement|sponsored|share|follow|(?:table of )?contents|read more|related (?:posts|articles|tutorials)|improve this answer.*|[\w#+.]+\s*\d*)$`)
)

// Prose returns the paragraphs of an HTML fragment as plain text, one
// paragraph per item, with inline code in backticks. It's for the few
// sentences around a code block: scripts, menus and buttons are dropped,
// and only the last and first 4 KB of a long fragment are read.
func Prose(fragment string) []string {
	const most = 4 << 10
	if len(fragment) > 2*most {
		head, tail := fragment[:most], fragment[len(fragment)-most:]
		if i := strings.LastIndexByte(head, '<'); i > strings.LastIndexByte(head, '>') {
			head = head[:i] // don't leave half a tag
		}
		if i := strings.IndexByte(tail, '>'); i >= 0 && (strings.IndexByte(tail, '<') < 0 || strings.IndexByte(tail, '<') > i) {
			tail = tail[i+1:]
		}
		fragment = strings.ToValidUTF8(head, "") + "<p>" + strings.ToValidUTF8(tail, "")
	}
	s := noise.ReplaceAllString(fragment, "")
	s = inlineCode.ReplaceAllStringFunc(s, func(c string) string {
		inner := strings.TrimSpace(anyTag.ReplaceAllString(inlineCode.FindStringSubmatch(c)[1], ""))
		if inner == "" {
			return ""
		}
		return "`" + inner + "`"
	})
	s = listItem.ReplaceAllString(s, "\x00• ")
	s = breaks.ReplaceAllString(s, "\x00")
	s = html.UnescapeString(anyTag.ReplaceAllString(s, ""))
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		p = strings.Join(strings.Fields(p), " ")
		if p == "" || p == "•" {
			continue
		}
		out = append(out, p)
	}
	return out
}

// worth says whether a paragraph is something the author wrote about the
// code, rather than a button, a tab label or a one-word heading.
func worth(p string) bool {
	if chrome.MatchString(strings.TrimPrefix(p, "• ")) {
		return false
	}
	words := len(strings.Fields(p))
	return words >= 3 || (words == 2 && strings.ContainsAny(p[len(p)-1:], ".:!?"))
}

// Last joins the last paragraphs worth reading, up to about limit bytes:
// what the author said just before a code block. A paragraph that's too
// long keeps its last sentences and starts with "…".
func Last(paras []string, limit int) string {
	var got []string
	size := 0
	for i := len(paras) - 1; i >= 0 && len(got) < 2; i-- {
		p := paras[i]
		if !worth(p) {
			if len(got) > 0 {
				break // stay with the text right above the code
			}
			continue
		}
		if size+len(p) > limit {
			if len(got) == 0 {
				got = append(got, tailOf(p, limit))
			}
			break
		}
		got = append(got, p)
		size += len(p) + 1
	}
	for i, j := 0, len(got)-1; i < j; i, j = i+1, j-1 {
		got[i], got[j] = got[j], got[i]
	}
	return strings.Join(got, "\n")
}

// First joins the first paragraphs worth reading, up to about limit bytes:
// what the author said just after a code block. A paragraph that's too
// long keeps its first sentences and ends with "…".
func First(paras []string, limit int) string {
	var got []string
	size := 0
	for _, p := range paras {
		if strings.HasSuffix(p, ":") {
			break // "To iterate backwards:" introduces the next block
		}
		if !worth(p) {
			if len(got) > 0 {
				break
			}
			continue
		}
		if size+len(p) > limit {
			if len(got) == 0 {
				got = append(got, headOf(p, limit))
			}
			break
		}
		got = append(got, p)
		size += len(p) + 1
		if len(got) == 2 {
			break
		}
	}
	return strings.Join(got, "\n")
}

// headOf keeps p's first sentences that fit in limit bytes.
func headOf(p string, limit int) string {
	end := 0
	for _, m := range sentence.FindAllStringIndex(p, -1) {
		if m[1] > limit {
			break
		}
		end = m[1]
	}
	if end == 0 { // one long sentence: cut between words
		end = strings.LastIndexByte(p[:limit], ' ')
		if end <= 0 {
			end = limit
		}
	}
	return strings.ToValidUTF8(strings.TrimSpace(p[:end]), "") + " …"
}

// tailOf keeps p's last sentences that fit in limit bytes.
func tailOf(p string, limit int) string {
	start := -1
	for _, m := range sentence.FindAllStringIndex(p, -1) {
		if len(p)-m[1] <= limit && m[1] < len(p) {
			start = m[1]
			break
		}
	}
	if start < 0 { // one long sentence: cut between words
		start = len(p) - limit
		if i := strings.IndexByte(p[start:], ' '); i >= 0 {
			start += i + 1
		}
	}
	return "… " + strings.ToValidUTF8(strings.TrimSpace(p[start:]), "")
}

func firstLabel(attrs string) string {
	if m := label.FindStringSubmatch(attrs); m != nil {
		return m[1]
	}
	return ""
}

// Title returns the page's <title>, or "".
func Title(page string) string {
	m := title.FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	return strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
}
