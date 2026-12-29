package htmltomarkdown

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestSharedConverterIsConcurrentAndResetsAfterCalls(t *testing.T) {
	conv := NewWithOptions(Options{"list_item_style_alternate": "*"})
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				got, err := conv.Convert("<ul><li>A</li></ul>")
				if err != nil {
					errs <- err
					return
				}
				if got != "- A" {
					errs <- fmt.Errorf("got %q, want %q", got, "- A")
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestLimitsAndReuse(t *testing.T) {
	conv := New()
	conv.Config().SetMaxInputBytes(8)

	_, err := conv.Convert("ééééé") // 10 UTF-8 bytes
	if !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("got %v, want ErrInputTooLarge", err)
	}
	var tooLarge *InputTooLargeError
	if !errors.As(err, &tooLarge) || tooLarge.Limit != 8 || tooLarge.Actual != 10 {
		t.Fatalf("unexpected InputTooLargeError: %#v", tooLarge)
	}

	conv.Config().SetMaxInputBytes(DefaultMaxInputBytes).SetMaxDepth(8)
	deep := strings.Repeat("<div>", 1000) + "x" + strings.Repeat("</div>", 1000)
	_, err = conv.Convert(deep)
	if !errors.Is(err, ErrDepthLimit) {
		t.Fatalf("got %v, want ErrDepthLimit", err)
	}
	var depthErr *DepthLimitError
	if !errors.As(err, &depthErr) || depthErr.Limit != 8 {
		t.Fatalf("unexpected DepthLimitError: %#v", depthErr)
	}

	got, err := conv.Convert("<p>Oak</p>")
	if err != nil || got != "Oak" {
		t.Fatalf("reuse after errors: got (%q, %v), want (%q, nil)", got, err, "Oak")
	}
}

type customPreConverter struct{}

func (customPreConverter) SupportedTags() []string { return []string{"aside"} }

func (customPreConverter) PreConvert(e *ElementMut, ctx *ConversionContext) error {
	for _, id := range e.SnapshotChildren() {
		if child, ok := e.Get(id); ok && child.TagName() == "span" {
			e.Detach(id)
		}
	}
	if _, ok := ctx.Config().GetOption("custom-key"); !ok {
		return errors.New("pre-convert")
	}
	return nil
}

func (customPreConverter) Convert(e Element, _ *ConversionContext) (string, error) {
	return e.Value(), nil
}

func TestCustomPreConverterChangesSnapshot(t *testing.T) {
	conv := New()
	conv.Environment().AddConverter(customPreConverter{})

	_, err := conv.Convert("<aside>Oak<span>Ash</span></aside>")
	if !errors.Is(err, ErrConverter) || err.Error() != "pre-convert" {
		t.Fatalf("got %v, want pre-convert error", err)
	}

	got, err := conv.SetOptions(Options{"custom-key": true}).Convert("<aside>Oak<span>Ash</span></aside>")
	if err != nil || got != "Oak" {
		t.Fatalf("got (%q, %v), want (%q, nil)", got, err, "Oak")
	}
}

func TestMalformedTableSourceDisablesCodeMarkdown(t *testing.T) {
	conv := New()
	conv.Environment().AddConverter(TableConverter{})

	for _, source := range []string{
		"<table><tr><td><table><tr><td>x</td></tr></table></td></tr></table>",
		"<table><div>x</div><tr><td>y</td></tr></table>",
		"<table><col><tr><td>y</td></tr></table>",
		"<tbody><tr><td>z</td></tr></tbody>",
	} {
		got, err := conv.Convert("<p><code>x()</code></p>" + source)
		if err != nil {
			t.Fatalf("%s: unexpected err %v", source, err)
		}
		if !strings.HasPrefix(got, "<code>x&#40;&#41;</code>") {
			t.Fatalf("%s: got %q, want encoded code prefix", source, got)
		}
	}

	validColgroup := "<p><code>x()</code></p><table><colgroup><col></colgroup><tr><td>y</td></tr></table>"
	got, err := conv.Convert(validColgroup)
	if err != nil || !strings.HasPrefix(got, "`x()`") {
		t.Fatalf("valid colgroup: got (%q, %v)", got, err)
	}

	commentAndScript := `<p><code>x()</code></p><!-- <td>not a tag</td> --><script>const text = "<tr>";</script>`
	got, err = conv.Convert(commentAndScript)
	if err != nil || !strings.HasPrefix(got, "`x()`") {
		t.Fatalf("comment/script: got (%q, %v)", got, err)
	}
}

func TestConfigurationHasAllDefaults(t *testing.T) {
	cfg := DefaultConfiguration()
	if got := len(cfg.Options()); got != 13 {
		t.Fatalf("default option count = %d, want 13", got)
	}
	if _, ok := cfg.GetOption("list_item_style_alternate"); ok {
		t.Fatal("list_item_style_alternate should be unset by default")
	}
	if cfg.MaxDepth != DefaultMaxDepth {
		t.Fatalf("MaxDepth = %d, want %d", cfg.MaxDepth, DefaultMaxDepth)
	}
	if cfg.MaxInputBytes != DefaultMaxInputBytes {
		t.Fatalf("MaxInputBytes = %d, want %d", cfg.MaxInputBytes, DefaultMaxInputBytes)
	}
}

func TestSiblingPositionChangesAfterReplacementAndDetachment(t *testing.T) {
	doc, err := ParseDocument("<ol> <li>a</li> x <li>b</li><!-- c --><li>c</li> </ol>")
	if err != nil {
		t.Fatal(err)
	}
	var list Element
	found := false
	for cur, ok := doc.Root(), true; ok; cur, ok = cur.Next() {
		if cur.TagName() == "ol" {
			list = cur
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no ol found")
	}
	ids := doc.childIDs(list.id)
	wanted := []int{0, 1, 2, 3, 4, 5, 5}
	if len(ids) != len(wanted) {
		t.Fatalf("child count = %d, want %d", len(ids), len(wanted))
	}
	for _, idx := range []int{6, 3, 6, 0, 1, 5, 2, 4, 0, 6} {
		if got := doc.element(ids[idx]).SiblingPosition(); got != wanted[idx] {
			t.Fatalf("idx %d: got %d, want %d", idx, got, wanted[idx])
		}
	}
	edit := &ElementMut{doc: doc, id: list.id, capturedPrev: NoNode}
	edit.ReplaceText(ids[1], "")
	if got := doc.element(ids[1]).SiblingPosition(); got != 0 {
		t.Fatalf("detached id[1]: got %d, want 0", got)
	}
	if got := doc.element(ids[2]).SiblingPosition(); got != 1 {
		t.Fatalf("id[2]: got %d, want 1", got)
	}
	if got := doc.element(ids[3]).SiblingPosition(); got != 2 {
		t.Fatalf("id[3]: got %d, want 2", got)
	}
	if got := doc.element(ids[6]).SiblingPosition(); got != 4 {
		t.Fatalf("id[6]: got %d, want 4", got)
	}
	edit.ReplaceText(ids[3], "")
	if got := doc.element(ids[4]).SiblingPosition(); got != 2 {
		t.Fatalf("id[4]: got %d, want 2", got)
	}
	if got := doc.element(ids[6]).SiblingPosition(); got != 3 {
		t.Fatalf("id[6]: got %d, want 3", got)
	}
}

func TestBlockedCycleKeepsTreeIntact(t *testing.T) {
	doc, err := ParseDocument("<p><b>x</b></p>")
	if err != nil {
		t.Fatal(err)
	}
	var p Element
	for cur, ok := doc.Root(), true; ok; cur, ok = cur.Next() {
		if cur.TagName() == "p" {
			p = cur
			break
		}
	}
	child, ok := p.firstChild()
	if !ok {
		t.Fatal("missing child")
	}
	edit := &ElementMut{doc: doc, id: p.id, capturedPrev: NoNode}
	edit.ReparentNodeInto(p.id, child.id)
	if got := edit.AsElement().ChildrenAsString(); got != "<p><b>x</b></p>" {
		t.Fatalf("got %q, want %q", got, "<p><b>x</b></p>")
	}
}

func TestRepeatedRootAttributesMergeLinearly(t *testing.T) {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>")
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&b, `<html a%d="v%d" dup="first">`, i, i)
	}
	b.WriteString("<p>Oak</p></html>")

	doc, err := ParseDocument(b.String())
	if err != nil {
		t.Fatal(err)
	}
	var rootHTML Element
	found := false
	for cur, ok := doc.Root(), true; ok; cur, ok = cur.Next() {
		if cur.TagName() == "html" {
			rootHTML = cur
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no html root")
	}
	if got, ok := rootHTML.Attribute("a0"); !ok || got != "v0" {
		t.Fatalf("a0 = (%q, %v)", got, ok)
	}
	if got, ok := rootHTML.Attribute("a1999"); !ok || got != "v1999" {
		t.Fatalf("a1999 = (%q, %v)", got, ok)
	}
	if got, ok := rootHTML.Attribute("dup"); !ok || got != "first" {
		t.Fatalf("dup = (%q, %v)", got, ok)
	}
	attrs := rootHTML.Attributes()
	if len(attrs) != 2001 {
		t.Fatalf("attr len = %d, want 2001", len(attrs))
	}
	if attrs[0] != [2]string{"a0", "v0"} || attrs[1] != [2]string{"dup", "first"} || attrs[2000] != [2]string{"a1999", "v1999"} {
		t.Fatalf("unexpected attr ordering: first=%v second=%v last=%v", attrs[0], attrs[1], attrs[2000])
	}
}

func TestReclaimsDetachedBuffersAcrossDeepNesting(t *testing.T) {
	conv := NewWithOptions(Options{"strip_tags": true})
	leaf := strings.Repeat("x", 32*1024)
	depth := 400
	singleChild := strings.Repeat("<div>", depth) + leaf + strings.Repeat("</div>", depth)

	doc, err := parseHTML(singleChild, 512)
	if err != nil {
		t.Fatal(err)
	}
	rootID := NoNode
	for cur := doc.nodes[rootNode].first; cur != NoNode; cur = doc.nodes[cur].next {
		if doc.nodes[cur].tag == "html" {
			rootID = cur
			break
		}
	}
	ctx := &ConversionContext{config: conv.Config(), removed: map[string]struct{}{}}
	peak := 0
	if err := walkDocument(conv.Environment(), doc, rootID, ctx, 512, &peak); err != nil {
		t.Fatal(err)
	}
	retained := 0
	for i := range doc.nodes {
		retained += len(doc.nodes[i].text)
	}
	if peak > len(leaf)*3+16384 {
		t.Fatalf("peak live text bytes %d exceeded linear bound", peak)
	}
	if retained > len(leaf)*2+8192 {
		t.Fatalf("retained bytes %d exceeded linear bound", retained)
	}
	got, err := conv.Convert(singleChild)
	if err != nil || got != leaf {
		t.Fatalf("convert deep single child failed: err=%v len=%d", err, len(got))
	}
}

func TestTypedConfigSettersAndOptionLimits(t *testing.T) {
	cfg := DefaultConfiguration()
	cfg.SetHeaderStyle(HeaderStyleAtx).
		SetStripTags(true).
		SetStripPlaceholderLinks(true).
		SetHardBreak(true).
		SetUseAutolinks(false).
		SetBoldStyle("__").
		SetItalicStyle("_").
		SetRemoveNodes("script style").
		SetListItemStyle("*").
		SetListItemStyleAlternate("+").
		SetTablePipeEscape("&#124;").
		SetTableCaptionSide(TableCaptionSideBottom).
		SetPreserveComments(PreserveCommentsSelected("keep"))

	env := CreateDefaultEnvironment(cfg)
	env.AddConverter(TableConverter{})
	conv := NewWithEnvironment(env)

	got, err := conv.Convert("<h1>Title</h1><p><strong>a</strong><em>b</em><br>c</p><!-- keep --><!-- drop --><script>x</script><table><caption>Cap</caption><tr><td>x|y</td></tr></table>")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "# Title\n\n__a___b_\nc\n\n<!-- keep -->\n\n| x&#124;y |\n|---|\n\nCap"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	// TableCaptionSideNone suppresses caption.
	cfg.SetTableCaptionSide(TableCaptionSideNone)
	env2 := CreateDefaultEnvironment(cfg)
	env2.AddConverter(TableConverter{})
	got2, err := NewWithEnvironment(env2).Convert("<table><caption>Cap</caption><tr><td>a</td></tr></table>")
	if err != nil || got2 != "| a |\n|---|" {
		t.Fatalf("caption none: got (%q, %v)", got2, err)
	}

	// PreserveCommentsAll preserves safe comments, drops unsafe ones.
	cfgAll := DefaultConfiguration().SetPreserveComments(PreserveCommentsAll())
	got3, err := NewWithEnvironment(CreateDefaultEnvironment(cfgAll)).Convert("<p>a<!-- ok --><!--a--b--></p>")
	if err != nil || got3 != "a<!-- ok -->" {
		t.Fatalf("preserve all: got (%q, %v)", got3, err)
	}

	// Explicit max_input_bytes = 0 via Options rejects non-empty input.
	zeroCap := NewWithOptions(Options{"max_input_bytes": 0})
	if _, err := zeroCap.Convert("a"); !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("max_input_bytes=0: got %v, want ErrInputTooLarge", err)
	}
	if got, err := zeroCap.Convert(""); err != nil || got != "" {
		t.Fatalf("max_input_bytes=0 empty: got (%q, %v)", got, err)
	}

	// UnlimitedInputBytes disables the default cap.
	unlimited := New()
	unlimited.Config().SetMaxInputBytes(UnlimitedInputBytes)
	if got, err := unlimited.Convert("<p>Oak</p>"); err != nil || got != "Oak" {
		t.Fatalf("unlimited: got (%q, %v)", got, err)
	}

	// Nil receiver uses defaults safely.
	var nilConv *HtmlConverter
	if got, err := nilConv.Convert("<p>Oak</p>"); err != nil || got != "Oak" {
		t.Fatalf("nil converter: got (%q, %v)", got, err)
	}
}

func TestChooseMarkerLinearOnAdversarialMarkers(t *testing.T) {
	var b strings.Builder
	b.WriteString("<p>")
	for i := 0; i < 5000; i++ {
		fmt.Fprintf(&b, "h2m%dz ", i)
	}
	b.WriteString("</p>")
	input := b.String()
	// Also include huge numeric suffixes that would overflow 32-bit and 64-bit ints.
	input += " h2m2147483648z h2m999999999999999999999999z"
	m := chooseMarker(input)
	if m != "h2m5000z" {
		t.Fatalf("chooseMarker = %q, want %q", m, "h2m5000z")
	}
	if strings.Contains(strings.ToLower(input), m) {
		t.Fatalf("marker %q collided with input", m)
	}
}

func TestFosterTableTextAccumulationLinear(t *testing.T) {
	conv := New()
	conv.Environment().AddConverter(TableConverter{})

	// Ignored end tags inside <table> split text into many adjacent foster-text
	// tokens that appendText must accumulate linearly via strings.Builder.
	input := "<table>" + strings.Repeat("a</p>", 10000) + "<tr><td>ok</td></tr></table>"
	got, err := conv.Convert(input)
	if err != nil {
		t.Fatal(err)
	}
	if got != "| ok |\n|---|" {
		t.Fatalf("got %q, want %q", got, "| ok |\n|---|")
	}
}

func TestTablePipeEscapingLinear(t *testing.T) {
	conv := New()
	conv.Environment().AddConverter(TableConverter{})

	// Many escaped pipes in a table cell must convert in linear time without copying the prefix.
	const n = 20000
	input := "<table><tr><td>" + strings.Repeat(`\|`, n) + "</td></tr></table>"
	got, err := conv.Convert(input)
	if err != nil {
		t.Fatal(err)
	}
	want := "| " + strings.Repeat(`\\\|`, n) + " |\n|---|"
	if got != want {
		t.Fatalf("escaped pipe table cell mismatch: got len %d, want len %d", len(got), len(want))
	}
}

func TestProcessingInstructionEntitiesStayEncoded(t *testing.T) {
	input := "<p><?pi ?&gt;&lt;script&gt;alert(1)&lt;/script&gt;?></p>"
	got, err := New().Convert(input)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "<script>") {
		t.Fatalf("PI entity decoding introduced literal <script>: %q", got)
	}
	if !strings.Contains(got, "?&gt;&lt;script&gt;") {
		t.Fatalf("expected PI entities to remain encoded, got %q", got)
	}
}

func TestOutOfRangeFloatMaxInputBytesDoesNotDisableCap(t *testing.T) {
	for _, raw := range []any{
		math.Exp2(float64(strconv.IntSize - 1)),
		float64(math.MaxInt64),
		math.Exp2(63),
		1e30,
		uint64(math.MaxUint64),
		-5,
	} {
		cfg := DefaultConfiguration().SetOption("max_input_bytes", raw)
		_, limit := cfg.limits()
		if limit != DefaultMaxInputBytes {
			t.Fatalf("max_input_bytes=%v: got limit %d, want DefaultMaxInputBytes (%d)", raw, limit, DefaultMaxInputBytes)
		}
	}

	// Explicit UnlimitedInputBytes (-1) remains allowed.
	cfgUnlim := DefaultConfiguration().SetOption("max_input_bytes", UnlimitedInputBytes)
	if _, limit := cfgUnlim.limits(); limit != UnlimitedInputBytes {
		t.Fatalf("explicit UnlimitedInputBytes: got %d, want %d", limit, UnlimitedInputBytes)
	}
}

func TestOrderedListStartRejectsGoSpecificNumberSyntax(t *testing.T) {
	conv := New()
	for _, html := range []string{
		`<ol start="1_000"><li>Oak</li></ol>`,
		`<ol start="0x1p4"><li>Oak</li></ol>`,
	} {
		got, err := conv.Convert(html)
		if err != nil {
			t.Fatalf("%s: unexpected error %v", html, err)
		}
		if got != "1. Oak" {
			t.Fatalf("%s: got %q, want %q", html, got, "1. Oak")
		}
	}
}

func TestSharedDocumentSiblingPosition(t *testing.T) {
	doc, err := ParseDocument("<p>first<b>second</b></p>")
	if err != nil {
		t.Fatal(err)
	}
	var bold Element
	for i := range doc.nodes {
		if doc.nodes[i].tag == "b" {
			bold = doc.element(NodeID(i))
		}
	}
	if bold.doc == nil {
		t.Fatal("missing bold element")
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if got := bold.SiblingPosition(); got != 2 {
				t.Errorf("position %d", got)
			}
		})
	}
	wg.Wait()
}

// Compared with league/html-to-markdown 5.2.4 using preserve_comments.
func TestParserExamples(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"<table><tr><td>x</th>z</table>", "<table><tr><td>xz</td></tr></table>"},
		{"<table><tr><th>x</td>z</table>", "<table><tr><th>xz</th></tr></table>"},
		{"<p><!-- a &amp; b &#65; --></p>", "<!-- a &amp; b &#65; -->"},
		// libxml returns "<svg>&lt;!\\[CDATA\\[ &amp;  **\\]\\]&gt;**</svg>"
		{"<svg><![CDATA[ &amp; <b> ]]></svg>", "<svg>&lt;!\\[CDATA\\[ &amp; &lt;b&gt; \\]\\]&gt;</svg>"},
		{"<noscript> x</noscript>y", "<noscript> x</noscript>y"},
		{"<pre>\nx</pre>", "```\nx\n```"},
		{"<pre><caption>\n</caption></pre>", "```\n<caption>\n</caption>\n```"},
		{"<pre><td>\n<b>y</b></td>z", "```\n<td>\n<b>y</b></td>z\n```"},
		{"<table><caption>c<th>x</th></table>", "<table><caption>c<th>x</th></caption></table>"},
		// libxml returns "<svg viewbox=\"0 0 1 1\"><lineargradient gradientunits=\"x\"></lineargradient></svg>"
		{"<svg viewBox=\"0 0 1 1\"><linearGradient gradientUnits=\"x\"></linearGradient></svg>", "<svg viewBox=\"0 0 1 1\"><linearGradient gradientUnits=\"x\"></linearGradient></svg>"},
		// libxml returns "<custom checked=\"checked\" disabled=\"disabled\" foo=\"\"></custom>"
		{"<custom disabled checked foo></custom>", "<custom checked=\"\" disabled=\"\" foo=\"\"></custom>"},
		{"<table>A<tr><td>B</td></tr>C</table>", "<table>A<tr><td>B</td></tr>C</table>"},
		{"<ol start=\"\f3\f\"><li>a</li><li>b</li></ol>", "3. a\n4. b"},
		{"<p><!-- &lt; &#65; &amp;amp; --></p>", "<!-- &lt; &#65; &amp;amp; -->"},
		// libxml returns "<table>**outside**<tr><td>inside</td></tr></table>"
		{"<table><b>outside</b><tr><td>inside</td></tr></table>", "**outside**<table><tr><td>inside</td></tr></table>"},
		{"<svg><![CDATA[ &amp; &#65; ]]></svg>", "<svg>&lt;!\\[CDATA\\[ &amp; A \\]\\]&gt;</svg>"},
		{"<pre><listing>\nx</listing></pre>", "```\n<listing>\nx</listing>\n```"},
		{"<head><noscript> x</noscript></head><body>y</body>", "<noscript> x</noscript></head><body>y"},
		{"<noscript><p>abc</p></noscript>", "<noscript>abc\n\n</noscript>"},
		{"<table><caption>c<td>x</td></table>", "<table><caption>c<td>x</td></caption></table>"},
		{"<ol start=\" \f-3.5\f \"><li>a</li></ol>", "1. a"},
		{"<ol start=\"\f+2e1\f\"><li>b</li></ol>", "20. b"},
		{"<p><!-- &#45;&#45; --></p>", "<!-- &#45;&#45; -->"},
	} {
		got, err := NewWithOptions(Options{"preserve_comments": true}).Convert(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q, %v, want %q", tc.input, got, err, tc.want)
		}
	}
}
