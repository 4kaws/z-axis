package htmlcode

import (
	"reflect"
	"strings"
	"testing"
)

func TestBlocks(t *testing.T) {
	page := `<p>Use slicing:</p>
<pre class="lang-py s-code-block"><code class="hljs language-python">xs[::-<span class="hljs-number">1</span>]
</code></pre>
<p>Inline <code>reversed()</code> is not a block.</p>
<PRE><code>
if a &lt; b &amp;&amp; c:
    print(&quot;&lt;div&gt;&quot;)
</code></PRE>
<pre>line one<br>line two<br/>line three</pre>
<pre><code>   </code></pre>`
	got := Blocks(page, 80)
	want := []string{"xs[::-1]", "if a < b && c:\n    print(\"<div>\")", "line one\nline two\nline three"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Blocks = %q, want %q", got, want)
	}
	if got := Blocks("<pre><code>a\nb\nc</code></pre>", 2); len(got) != 0 {
		t.Errorf("blocks over maxLines should be skipped, got %q", got)
	}
}

func TestTitle(t *testing.T) {
	if got := Title("<html><head><TITLE>\n  Lists &amp; tuples \n</TITLE></head>"); got != "Lists & tuples" {
		t.Errorf("Title = %q", got)
	}
	if Title("<p>none</p>") != "" {
		t.Error("no title should give empty string")
	}
}

func TestLabeledBlocks(t *testing.T) {
	page := `<pre class="lang-py prettyprint-override"><code>a = 1</code></pre>
<pre><code class="hljs language-cpp">int a;</code></pre>
<div class="highlight-python3 notranslate"><div class="highlight"><pre><span>b = 2</span></pre></div></div>
<pre>no label</pre>
<pre lang="en">plain html lang</pre>`
	got := LabeledBlocks(page, 0)
	want := []Block{{Code: "a = 1", Label: "py"}, {Code: "int a;", Label: "cpp"}, {Code: "b = 2", Label: "python3"}, {Code: "no label"}, {Code: "plain html lang", Label: "en"}}
	if len(got) != len(want) {
		t.Fatalf("got %d blocks: %+v", len(got), got)
	}
	for i := range want {
		if got[i].Code != want[i].Code || got[i].Label != want[i].Label {
			t.Errorf("block %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTextAroundBlocks(t *testing.T) {
	page := `<html><head><title>Lists</title><script>var x = "<p>not this</p>";</script></head><body>
<nav><a href="/">Home</a> <a href="/py">Python Tutorials and More</a></nav>
<p>Some intro that is far from the code.</p>
<h2>Reverse in place</h2>
<p>Use <code>list.reverse()</code> to reverse a list <em>in place</em>. It returns <code>None</code>.</p>
<div class="tabs"><span>Python3</span></div>
<pre><code class="language-python">xs.reverse()</code></pre>
<button>Copy code</button>
<p>This changes &amp; keeps the same list object.</p>
<p>Output:</p>
<pre>[3, 2, 1]</pre>
<ul><li>Slicing makes a new list instead.</li><li>So does reversed().</li></ul>
</body></html>`
	blocks := LabeledBlocks(page, 0)
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks", len(blocks))
	}
	b := blocks[0]
	wantBefore := "Reverse in place\nUse `list.reverse()` to reverse a list in place. It returns `None`."
	if b.Before != wantBefore {
		t.Errorf("before:\n got %q\nwant %q", b.Before, wantBefore)
	}
	if b.After != "This changes & keeps the same list object." {
		t.Errorf("after: %q", b.After)
	}
	// The output block: the words before it are the ones after the code.
	if blocks[1].Before != "This changes & keeps the same list object." {
		t.Errorf("second before: %q", blocks[1].Before)
	}
	if blocks[1].After != "• Slicing makes a new list instead.\n• So does reversed()." {
		t.Errorf("second after: %q", blocks[1].After)
	}
}

func TestLongTextIsShortened(t *testing.T) {
	long := "First sentence here. " + strings.Repeat("Middle words go on and on. ", 30) + "The last sentence matters most."
	before := Last([]string{long}, 80)
	if !strings.HasPrefix(before, "… ") || !strings.HasSuffix(before, "The last sentence matters most.") || len(before) > 90 {
		t.Errorf("Last: %q", before)
	}
	after := First([]string{long}, 80)
	if !strings.HasPrefix(after, "First sentence here.") || !strings.HasSuffix(after, " …") || len(after) > 90 {
		t.Errorf("First: %q", after)
	}
	word := strings.Repeat("abcdefghij ", 20)
	if got := First([]string{word}, 50); len(got) > 55 || !strings.HasSuffix(got, " …") {
		t.Errorf("First without sentences: %q", got)
	}
	if got := First([]string{"Done.", "To loop backwards instead:"}, 300); got != "" {
		t.Errorf("a paragraph introducing the next block was kept: %q", got)
	}
	if got := First([]string{"It works for all sequences, even strings.", "Or, for a copy:"}, 300); got != "It works for all sequences, even strings." {
		t.Errorf("First = %q", got)
	}
	if got := Last(nil, 50); got != "" {
		t.Errorf("Last(nil) = %q", got)
	}
}

func TestProseOfAHugeFragment(t *testing.T) {
	frag := "<p>Opening words of the article.</p>" + strings.Repeat("<div>filler text that nobody reads</div>", 500) + "<p>Words right before the code.</p>"
	paras := Prose(frag)
	if paras[0] != "Opening words of the article." || paras[len(paras)-1] != "Words right before the code." {
		t.Errorf("ends: %q ... %q", paras[0], paras[len(paras)-1])
	}
}
