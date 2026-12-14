package htmltomarkdown_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
)

type casesFile struct {
	Cases []map[string]any `json:"cases"`
}

type fixtureFile struct {
	GeneratedBy struct {
		Packages map[string]string `json:"packages"`
	} `json:"generated_by"`
	Group string `json:"group"`
	Cases []struct {
		ID  string `json:"id"`
		Out any    `json:"out"`
	} `json:"cases"`
}

func runConformanceGroup(t *testing.T, group string) {
	t.Helper()

	casesRaw, err := os.ReadFile(filepath.Join("testdata", "conformance", "cases", group+".json"))
	if err != nil {
		t.Fatalf("read cases/%s.json: %v", group, err)
	}
	fixturesRaw, err := os.ReadFile(filepath.Join("testdata", "conformance", "fixtures", group+".json"))
	if err != nil {
		t.Fatalf("read fixtures/%s.json: %v", group, err)
	}

	var cf casesFile
	if err := json.Unmarshal(casesRaw, &cf); err != nil {
		t.Fatalf("decode cases/%s.json: %v", group, err)
	}
	var ff fixtureFile
	if err := json.Unmarshal(fixturesRaw, &ff); err != nil {
		t.Fatalf("decode fixtures/%s.json: %v", group, err)
	}
	if len(cf.Cases) != len(ff.Cases) {
		t.Fatalf("%s: case count %d != fixture count %d", group, len(cf.Cases), len(ff.Cases))
	}
	if got := ff.GeneratedBy.Packages["league/html-to-markdown"]; got != "5.2.4" {
		t.Fatalf("%s: unexpected upstream fixture package version %q", group, got)
	}

	var failures []string
	for i, input := range cf.Cases {
		expected := ff.Cases[i]
		id, _ := input["id"].(string)
		if id != expected.ID {
			t.Fatalf("%s[%d]: case id %q != fixture id %q", group, i, id, expected.ID)
		}
		actual, err := dispatchCase(input)
		if err != nil {
			t.Fatalf("%s#%s: dispatch failed: %v", group, id, err)
		}
		actualNorm := normalizeJSON(t, actual)
		phpNorm := normalizeJSON(t, expected.Out)
		if intentionalDifference(t, group, id, phpNorm, actualNorm) {
			continue
		}
		if !reflect.DeepEqual(phpNorm, actualNorm) {
			failures = append(failures, fmt.Sprintf("%s#%s\n  PHP %s\n  Go  %s", group, id, compactJSON(phpNorm), compactJSON(actualNorm)))
		}
	}
	if len(failures) > 0 {
		maxShow := min(len(failures), 25)
		t.Fatalf("%s: %d failures (showing first %d):\n%s", group, len(failures), maxShow, strings.Join(failures[:maxShow], "\n"))
	}
}

func normalizeJSON(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal value: %v", err)
	}
	var out any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode normalized value: %v", err)
	}
	return out
}

func compactJSON(v any) string {
	b, _ := json.Marshal(v)
	s := string(b)
	if len(s) > 450 {
		return s[:450]
	}
	return s
}

func intentionalDifference(t *testing.T, group, id string, phpVal, goVal any) bool {
	t.Helper()
	var wantPHP, wantGo any
	switch {
	case group == "edge" && id == "repeated-list":
		wantPHP = normalizeJSON(t, []string{"- A\n- B", "* A\n* B"})
		wantGo = normalizeJSON(t, []string{"- A\n- B", "- A\n- B"})
	case group == "upstream" && id == "malformed-html-2":
		wantPHP = normalizeJSON(t, "***Strong italic*** Regular text")
		wantGo = normalizeJSON(t, "***Strong italic*** *Regular text*")
	default:
		return false
	}
	if !reflect.DeepEqual(phpVal, wantPHP) {
		t.Fatalf("PHP %s#%s changed: got %s, want %s", group, id, compactJSON(phpVal), compactJSON(wantPHP))
	}
	if !reflect.DeepEqual(goVal, wantGo) {
		t.Fatalf("Go %s#%s mismatch: got %s, want %s", group, id, compactJSON(goVal), compactJSON(wantGo))
	}
	return true
}

type testStringer string

func (s testStringer) String() string { return string(s) }

type customTestConverter struct {
	tag string
}

func (c customTestConverter) SupportedTags() []string { return []string{c.tag} }

func (c customTestConverter) Convert(e htmltomarkdown.Element, _ *htmltomarkdown.ConversionContext) (string, error) {
	if c.tag == "blink" {
		return "", errors.New("Failed")
	}
	return "`" + e.Value() + "`", nil
}

func outcome(s string, err error) any {
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return s
}

func mapOptions(v any) htmltomarkdown.Options {
	m, ok := v.(map[string]any)
	if !ok {
		return htmltomarkdown.Options{}
	}
	out := make(htmltomarkdown.Options, len(m))
	for k, val := range m {
		out[k] = val
	}
	return out
}

func dispatchCase(c map[string]any) (any, error) {
	fn, _ := c["fn"].(string)
	if fn == "" {
		fn = "convert"
	}
	htmlInput, _ := c["html"].(string)

	switch fn {
	case "sanitize":
		return htmltomarkdown.Sanitize(htmlInput), nil
	case "bookstack":
		s, err := runBookstack(htmlInput)
		return outcome(s, err), nil
	case "coerce":
		if strVal, ok := c["stringable"].(string); ok {
			s, err := htmltomarkdown.CoerceToString(testStringer(strVal))
			return outcome(s, err), nil
		}
		s, err := htmltomarkdown.CoerceToString(c["value"])
		return outcome(s, err), nil
	case "defaults":
		return htmltomarkdown.DefaultConfiguration().Options(), nil
	case "pi_element":
		doc, err := htmltomarkdown.ParseDocument(htmlInput)
		if err != nil {
			return nil, err
		}
		var pi htmltomarkdown.Element
		found := false
		for cur, ok := doc.Root(), true; ok; cur, ok = cur.Next() {
			if cur.TagName() == "inside" {
				pi = cur
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("no inside PI found")
		}
		var nextTag any
		if next, ok := pi.Next(); ok {
			nextTag = next.TagName()
		}
		return map[string]any{
			"tag":       pi.TagName(),
			"value":     pi.Value(),
			"canonical": pi.ChildrenAsString(),
			"raw":       htmltomarkdown.RawHTMLFromElement(pi),
			"next":      nextTag,
		}, nil
	case "configuration":
		cfg := htmltomarkdown.NewConfiguration(mapOptions(c["options"]))
		cfg.Merge(mapOptions(c["merge"]))
		merged := cfg.Options()
		cfg.Replace(mapOptions(c["replace"])).SetOption("custom", "set")
		return []any{merged, cfg.Options()}, nil
	case "element":
		doc, err := htmltomarkdown.ParseDocument(htmlInput)
		if err != nil {
			return nil, err
		}
		var el htmltomarkdown.Element
		found := false
		for cur, ok := doc.Root(), true; ok; cur, ok = cur.Next() {
			if cur.TagName() == "div" {
				el = cur
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("no div found")
		}
		children := el.Children()
		positions := make([]int, len(children))
		for i, ch := range children {
			positions[i] = ch.SiblingPosition()
		}
		var nextTag any
		if next, ok := el.Next(); ok {
			nextTag = next.TagName()
		}
		lookedUp, ok := doc.Get(el.NodeID())
		if !ok {
			return nil, errors.New("div handle lookup failed")
		}
		return map[string]any{
			"canonical":     el.ChildrenAsString(),
			"raw":           htmltomarkdown.RawHTMLFromElement(el),
			"value":         el.Value(),
			"positions":     positions,
			"detached":      doc.Root().SiblingPosition(),
			"ancestor":      el.IsDescendantOf("body"),
			"self_ancestor": el.IsDescendantOf("div"),
			"next":          nextTag,
			"equal":         el.Equals(lookedUp),
		}, nil
	case "environment":
		cfg := htmltomarkdown.DefaultConfiguration()
		cfg.SetOption("custom", "configured")
		env := htmltomarkdown.CreateDefaultEnvironment(cfg)
		initial := reflect.DeepEqual(env.ConverterForTag("code").SupportedTags(), []string{"code"})
		env.AddConverter(customTestConverter{tag: "blink"}).AddConverter(customTestConverter{tag: "code"})
		res, err := htmltomarkdown.NewWithEnvironment(env).Convert("<code><span>Oak</span></code>")
		if err != nil {
			return nil, err
		}
		replaced := res == "`Oak`"
		sameDefault := env.ConverterForTag("x") == env.ConverterForTag("_default")
		customOpt, _ := env.Config().GetOption("custom")
		return []any{initial, replaced, sameDefault, customOpt}, nil
	case "convert":
		conv := htmltomarkdown.NewWithOptions(mapOptions(c["options"]))
		if exts, ok := c["extensions"].([]any); ok {
			env := conv.Environment()
			for _, rawExt := range exts {
				ext, _ := rawExt.(string)
				switch ext {
				case "table":
					env.AddConverter(htmltomarkdown.TableConverter{})
				case "custom-code":
					env.AddConverter(customTestConverter{tag: "code"})
				case "custom-pi":
					env.AddConverter(customTestConverter{tag: "inside"})
				case "failing":
					env.AddConverter(customTestConverter{tag: "blink"})
				default:
					return nil, fmt.Errorf("unknown extension %q", ext)
				}
			}
		}
		if calls, ok := c["calls"].([]any); ok {
			out := make([]any, len(calls))
			for i, rawCall := range calls {
				s, _ := rawCall.(string)
				md, err := conv.Convert(s)
				out[i] = outcome(md, err)
			}
			return out, nil
		}
		if rep, ok := c["repeat"].([]any); ok && len(rep) == 4 {
			before, _ := rep[0].(string)
			part, _ := rep[1].(string)
			countFloat, _ := rep[2].(float64)
			after, _ := rep[3].(string)
			htmlInput = before + strings.Repeat(part, int(countFloat)) + after
		}
		md, err := conv.Convert(htmlInput)
		if err == nil {
			if digest, _ := c["digest"].(bool); digest {
				sum := sha256.Sum256([]byte(md))
				md = hex.EncodeToString(sum[:])
			}
		}
		return outcome(md, err), nil
	default:
		return nil, fmt.Errorf("unknown fixture function %q", fn)
	}
}

// BookStack 5-converter integration suite (matches Rust twin & PHP fixtures).
func runBookstack(html string) (string, error) {
	cfg := htmltomarkdown.DefaultConfiguration()
	cfg.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx).SetOption("use_autolinks", false)
	env := htmltomarkdown.NewEnvironment(cfg)
	env.AddConverter(htmltomarkdown.BlockquoteConverter{}).
		AddConverter(htmltomarkdown.CodeConverter{}).
		AddConverter(htmltomarkdown.CommentConverter{}).
		AddConverter(bookstackDivConverter{}).
		AddConverter(htmltomarkdown.EmphasisConverter{}).
		AddConverter(htmltomarkdown.HardBreakConverter{}).
		AddConverter(htmltomarkdown.HeaderConverter{}).
		AddConverter(htmltomarkdown.HorizontalRuleConverter{}).
		AddConverter(bookstackImageConverter{}).
		AddConverter(htmltomarkdown.LinkConverter{}).
		AddConverter(htmltomarkdown.ListBlockConverter{}).
		AddConverter(htmltomarkdown.ListItemConverter{}).
		AddConverter(bookstackParagraphConverter{}).
		AddConverter(htmltomarkdown.PreformattedConverter{}).
		AddConverter(htmltomarkdown.TextConverter{}).
		AddConverter(bookstackCheckboxConverter{}).
		AddConverter(bookstackSpacedFallbackConverter{})

	normalized := strings.ReplaceAll(html, "\r\n", "\n")
	remaining := normalized
	var prepared strings.Builder
	for {
		before, tail, found := strings.Cut(remaining, "<pre ")
		if !found {
			prepared.WriteString(remaining)
			break
		}
		prepared.WriteString(before)
		attrs, rest, hasClose := strings.Cut(tail, ">")
		if hasClose && !strings.ContainsRune(attrs, '\n') {
			prepared.WriteString("<pre>")
			remaining = rest
		} else {
			prepared.WriteString("<pre ")
			remaining = tail
		}
	}
	return htmltomarkdown.NewWithEnvironment(env).Convert(prepared.String())
}

func bookstackEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#039;",
	)
	return r.Replace(s)
}

type bookstackDivConverter struct{}

func (bookstackDivConverter) SupportedTags() []string { return []string{"div"} }
func (bookstackDivConverter) Kind() htmltomarkdown.ConverterKind {
	return htmltomarkdown.ConverterKindDiv
}
func (bookstackDivConverter) Convert(e htmltomarkdown.Element, ctx *htmltomarkdown.ConversionContext) (string, error) {
	diagram := e.AttributeOrEmpty("drawio-diagram")
	if diagram != "" && diagram != "0" {
		return fmt.Sprintf(`<div drawio-diagram="%s">%s</div>`+"\n\n", diagram, e.Value()), nil
	}
	return htmltomarkdown.DivConverter{}.Convert(e, ctx)
}

type bookstackImageConverter struct{}

func (bookstackImageConverter) SupportedTags() []string { return []string{"img"} }
func (bookstackImageConverter) Convert(e htmltomarkdown.Element, ctx *htmltomarkdown.ConversionContext) (string, error) {
	if p, ok := e.Parent(); ok {
		diagram := p.AttributeOrEmpty("drawio-diagram")
		if diagram != "" && diagram != "0" {
			return fmt.Sprintf(`<img src="%s" alt="%s"/>`,
				bookstackEscape(e.AttributeOrEmpty("src")),
				bookstackEscape(e.AttributeOrEmpty("alt")),
			), nil
		}
	}
	return htmltomarkdown.ImageConverter{}.Convert(e, ctx)
}

type bookstackParagraphConverter struct{}

func (bookstackParagraphConverter) SupportedTags() []string { return []string{"p"} }
func (bookstackParagraphConverter) Convert(e htmltomarkdown.Element, ctx *htmltomarkdown.ConversionContext) (string, error) {
	class := bookstackEscape(e.AttributeOrEmpty("class"))
	if strings.Contains(class, "callout") {
		return fmt.Sprintf(`<p class="%s">%s</p>`+"\n\n", class, e.Value()), nil
	}
	return htmltomarkdown.ParagraphConverter{}.Convert(e, ctx)
}

type bookstackCheckboxConverter struct{}

func (bookstackCheckboxConverter) SupportedTags() []string { return []string{"input"} }
func (bookstackCheckboxConverter) Convert(e htmltomarkdown.Element, _ *htmltomarkdown.ConversionContext) (string, error) {
	if !strings.EqualFold(e.AttributeOrEmpty("type"), "checkbox") {
		return e.Value(), nil
	}
	if checked, ok := e.Attribute("checked"); ok && checked == "checked" {
		return " [x] ", nil
	}
	return " [ ] ", nil
}

type bookstackSpacedFallbackConverter struct{}

func (bookstackSpacedFallbackConverter) SupportedTags() []string {
	return []string{"summary", "iframe"}
}
func (bookstackSpacedFallbackConverter) Convert(e htmltomarkdown.Element, _ *htmltomarkdown.ConversionContext) (string, error) {
	return htmltomarkdown.DecodeEntities(e.ChildrenAsString()) + "\n\n", nil
}

func TestConformanceUpstream(t *testing.T)     { runConformanceGroup(t, "upstream") }
func TestConformanceEdge(t *testing.T)         { runConformanceGroup(t, "edge") }
func TestConformanceAPI(t *testing.T)          { runConformanceGroup(t, "api") }
func TestConformancePathological(t *testing.T) { runConformanceGroup(t, "pathological") }
