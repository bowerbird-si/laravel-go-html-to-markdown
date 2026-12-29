package htmltomarkdown

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
)

type piEntry struct {
	target string
	data   string
}

type tableSource struct {
	stack      []string
	tableDepth int
	malformed  bool
	comments   bool
}

func isTableContainer(tag string) bool {
	switch tag {
	case "table", "thead", "tbody", "tfoot", "tr":
		return true
	default:
		return false
	}
}

func isVoidTag(tag string) bool {
	switch tag {
	case "area", "base", "br", "col", "embed", "hr", "img", "input",
		"link", "meta", "param", "source", "track", "wbr":
		return true
	default:
		return false
	}
}

func (t *tableSource) top() string {
	if len(t.stack) == 0 {
		return ""
	}
	return t.stack[len(t.stack)-1]
}

func (t *tableSource) close(tag string) {
	// Bound mismatched end-tag stack scans to 512 entries.
	limit := min(len(t.stack), 512)
	for i := 0; i < limit; i++ {
		idx := len(t.stack) - 1 - i
		if t.stack[idx] == tag {
			for j := idx; j < len(t.stack); j++ {
				if t.stack[j] == "table" {
					t.tableDepth--
				}
			}
			t.stack = t.stack[:idx]
			return
		}
	}
}

func (t *tableSource) start(tag string) {
	if t.tableDepth == 0 && tag != "table" {
		if tableTag(tag) {
			t.malformed = true
		}
		return
	}

	// HTML permits omitted end tags at these boundaries.
	if tableTag(tag) && tag != "table" {
		if tag == "td" || tag == "th" || tag == "tr" || tag == "thead" || tag == "tbody" || tag == "tfoot" {
			if top := t.top(); top == "td" || top == "th" {
				t.close(top)
			}
		}
		if tag == "tr" || tag == "thead" || tag == "tbody" || tag == "tfoot" {
			if t.top() == "tr" {
				t.close("tr")
			}
		}
		if tag == "thead" || tag == "tbody" || tag == "tfoot" {
			if top := t.top(); top == "thead" || top == "tbody" || top == "tfoot" {
				t.close(top)
			}
		}
	}

	p := t.top()
	switch p {
	case "table":
		if tag != "caption" && tag != "colgroup" && tag != "thead" && tag != "tbody" && tag != "tfoot" && tag != "tr" {
			t.malformed = true
		}
	case "thead", "tbody", "tfoot":
		if tag != "tr" {
			t.malformed = true
		}
	case "tr":
		if tag != "td" && tag != "th" {
			t.malformed = true
		}
	}

	switch tag {
	case "table":
		if t.tableDepth != 0 {
			t.malformed = true
		}
	case "td", "th":
		if p != "tr" {
			t.malformed = true
		}
	case "caption", "colgroup", "thead", "tbody", "tfoot":
		if p != "table" {
			t.malformed = true
		}
	}

	if !isVoidTag(tag) {
		t.stack = append(t.stack, tag)
		if tag == "table" {
			t.tableDepth++
		}
	}
}

func chooseMarker(input string) string {
	// Any candidate "h2m<digits>z" is at least 5 bytes long, so an input of
	// length L can contain at most L/5 distinct markers. A single linear scan
	// finds the smallest unused integer in O(L) time.
	used := make([]bool, len(input)/5+2)
	for i := 0; i+4 < len(input); i++ {
		if (input[i] != 'h' && input[i] != 'H') ||
			input[i+1] != '2' ||
			(input[i+2] != 'm' && input[i+2] != 'M') {
			continue
		}
		j := i + 3
		if j >= len(input) || input[j] < '0' || input[j] > '9' {
			continue
		}
		val := 0
		overflow := false
		maxVal := len(used) - 1
		for j < len(input) && input[j] >= '0' && input[j] <= '9' {
			if !overflow {
				d := int(input[j] - '0')
				if val > (maxVal-d)/10 {
					overflow = true
				} else {
					val = val*10 + d
				}
			}
			j++
		}
		if !overflow && j < len(input) && (input[j] == 'z' || input[j] == 'Z') {
			used[val] = true
		}
	}
	for i, seen := range used {
		if !seen {
			return "h2m" + strconv.Itoa(i) + "z"
		}
	}
	return "h2m" + strconv.Itoa(len(used)) + "z"
}

func splitPI(raw string) (string, string) {
	body := strings.TrimPrefix(raw, "?")
	for i := 0; i < len(body); i++ {
		if body[i] == ' ' || body[i] == '\t' || body[i] == '\n' || body[i] == '\r' || body[i] == '\f' {
			target := body[:i]
			data := strings.TrimLeft(body[i:], " \t\n\r\f")
			return target, data
		}
	}
	if target, ok := strings.CutSuffix(body, "?"); ok {
		return target, "?"
	}
	return body, ""
}

func attrKey(a xhtml.Attribute) string {
	if a.Namespace != "" {
		return a.Namespace + ":" + a.Key
	}
	return a.Key
}

func writeStartTag(buf *strings.Builder, name string, attrIdx int, attrKeyName, extraAttr string) {
	buf.WriteByte('<')
	buf.WriteString(name)
	if attrIdx >= 0 {
		buf.WriteByte(' ')
		buf.WriteString(attrKeyName)
		buf.WriteString(`="`)
		buf.WriteString(strconv.Itoa(attrIdx))
		buf.WriteByte('"')
	}
	if extraAttr != "" {
		buf.WriteByte(' ')
		buf.WriteString(extraAttr)
		buf.WriteString(`="1"`)
	}
	buf.WriteByte('>')
}

func parseHTML(input string, maxDepth int) (*Document, error) {
	marker := chooseMarker(input)
	explicitAttr := marker + "-exp"
	attrsRefAttr := marker + "-a"
	compatPrefix := marker + "-c-"
	piPrefix := marker + "-pi:"
	fosterPrefix := marker + "-ft:"

	var (
		buf          strings.Builder
		pis          []piEntry
		fosterTexts  []string
		savedAttrs   [][][2]string
		table        tableSource
		afterPre     bool
		codeDepth    int
		orphanLi     int
		bodySeen     bool
		inHead       bool
		hasContent   bool
		templateDep  int
		foreignDep   int
		htmlAttrs    [][2]string
		htmlAttrSeen map[string]struct{}
		bodyAttrs    [][2]string
		bodyAttrSeen map[string]struct{}
		// Preserve doctype text from the first doctype token if any.
		z = xhtml.NewTokenizer(strings.NewReader(input))
	)
	buf.Grow(len(input) + 64)

	stashAttrs := func(attrs []xhtml.Attribute) int {
		if len(attrs) == 0 {
			return -1
		}
		pairs := make([][2]string, len(attrs))
		for i, a := range attrs {
			pairs[i] = [2]string{attrKey(a), a.Val}
		}
		idx := len(savedAttrs)
		savedAttrs = append(savedAttrs, pairs)
		return idx
	}

	for {
		z.AllowCDATA(foreignDep > 0)
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			if z.Err() == io.EOF {
				break
			}
			return nil, z.Err()
		}

		restorePre := afterPre
		afterPre = false

		switch tt {
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			raw := string(z.Raw())
			tok := z.Token()
			name := tok.Data
			if name == "noscript" {
				// Match scripting_enabled = false so <noscript> children are tokenized normally.
				z.NextIsNotRawText()
			}
			afterPre = name == "pre" || name == "listing"
			if name == "head" {
				inHead = true
			}
			if name == "body" {
				inHead = false
				bodySeen = true
			}
			if name == "code" && tt == xhtml.StartTagToken {
				codeDepth++
			}
			if name == "template" && tt == xhtml.StartTagToken {
				templateDep++
			}
			if (name == "svg" || name == "math") && tt == xhtml.StartTagToken {
				foreignDep++
			}

			// libxml keeps a cell nested in a caption. Keep the token out of
			// the HTML5 table insertion modes until we copy the tree.
			captionCell := table.top() == "caption" && (name == "th" || name == "td")
			orphanTablePart := table.tableDepth == 0 && name != "table" && tableTag(name)
			liInCode := name == "li" && codeDepth != 0
			table.start(name)
			hasContent = true

			inNormalDoc := templateDep == 0 && foreignDep == 0
			if inNormalDoc && (name == "html" || name == "body") {
				// Deduplicate repeated root html/body attributes in O(1) to avoid
				// quadratic attribute merging inside golang.org/x/net/html.
				if name == "html" {
					if htmlAttrSeen == nil {
						htmlAttrSeen = make(map[string]struct{}, len(tok.Attr))
					}
					for _, a := range tok.Attr {
						k := attrKey(a)
						if _, exists := htmlAttrSeen[k]; !exists {
							htmlAttrSeen[k] = struct{}{}
							htmlAttrs = append(htmlAttrs, [2]string{k, a.Val})
						}
					}
					buf.WriteString("<html>")
				} else {
					if bodyAttrSeen == nil {
						bodyAttrSeen = make(map[string]struct{}, len(tok.Attr))
					}
					for _, a := range tok.Attr {
						k := attrKey(a)
						if _, exists := bodyAttrSeen[k]; !exists {
							bodyAttrSeen[k] = struct{}{}
							bodyAttrs = append(bodyAttrs, [2]string{k, a.Val})
						}
					}
					writeStartTag(&buf, "body", -1, attrsRefAttr, explicitAttr)
				}
				continue
			}

			if orphanTablePart || liInCode || captionCell || name == "noscript" {
				if liInCode && tt == xhtml.StartTagToken {
					orphanLi++
				}
				compat := compatPrefix + name
				extra := ""
				if name == "noscript" && inHead {
					extra = explicitAttr
				}
				writeStartTag(&buf, compat, stashAttrs(tok.Attr), attrsRefAttr, extra)
				if (orphanTablePart && name == "col") || tt == xhtml.SelfClosingTagToken {
					buf.WriteString("</")
					buf.WriteString(compat)
					buf.WriteByte('>')
				}
				continue
			}

			if name == "tbody" || name == "colgroup" || name == "head" {
				writeStartTag(&buf, name, stashAttrs(tok.Attr), attrsRefAttr, explicitAttr)
				continue
			}

			buf.WriteString(raw)

		case xhtml.EndTagToken:
			raw := string(z.Raw())
			tok := z.Token()
			name := tok.Data
			if name == "head" {
				inHead = false
			}
			if name == "code" && codeDepth > 0 {
				codeDepth--
			}
			if name == "template" && templateDep > 0 {
				templateDep--
			}
			if (name == "svg" || name == "math") && foreignDep > 0 {
				foreignDep--
			}
			orphanLiEnd := name == "li" && orphanLi != 0
			if orphanLiEnd {
				orphanLi--
			}
			captionCell := (name == "th" || name == "td") && len(table.stack) >= 2 && table.top() == name && table.stack[len(table.stack)-2] == "caption"
			if captionCell {
				table.close(name)
			}
			if name == "noscript" || captionCell || orphanLiEnd || (table.tableDepth == 0 && tableTag(name) && name != "table") {
				buf.WriteString("</")
				buf.WriteString(compatPrefix)
				buf.WriteString(name)
				buf.WriteByte('>')
			} else {
				table.close(name)
				buf.WriteString(raw)
			}

		case xhtml.TextToken:
			raw := string(z.Raw())
			// libxml treats the CDATA delimiters as text. Keep embedded
			// markup inert in foreign content.
			if foreignDep > 0 && strings.HasPrefix(raw, "<![CDATA[") && strings.HasSuffix(raw, "]]>") {
				buf.WriteString(strings.ReplaceAll(raw, "<", "&lt;"))
				continue
			}
			text := string(z.Text())
			if asciiTrim(text) != "" {
				hasContent = true
			}
			if isTableContainer(table.top()) {
				// Keep direct text inside table containers with the table so
				// html.Parse does not foster-parent it before <table>.
				idx := len(fosterTexts)
				fosterTexts = append(fosterTexts, text)
				buf.WriteString("<!--")
				buf.WriteString(fosterPrefix)
				buf.WriteString(strconv.Itoa(idx))
				buf.WriteString("-->")
				continue
			}
			if restorePre && strings.HasPrefix(text, "\n") {
				buf.WriteByte('\n')
			}
			buf.WriteString(raw)

		case xhtml.CommentToken:
			rawStr := string(z.Raw())
			isPI := strings.HasPrefix(rawStr, "<?")
			if isTableContainer(table.top()) {
				if isPI {
					table.malformed = true
				}
				table.comments = true
			}
			if isPI {
				inner := strings.TrimPrefix(rawStr, "<")
				inner = strings.TrimSuffix(inner, ">")
				target, data := splitPI(inner)
				idx := len(pis)
				pis = append(pis, piEntry{target: target, data: data})
				buf.WriteString("<!--")
				buf.WriteString(piPrefix)
				buf.WriteString(strconv.Itoa(idx))
				buf.WriteString("-->")
				continue
			}
			// x/net/html decodes character references in comments. Preserve
			// the original spelling through that single decode.
			if strings.HasPrefix(rawStr, "<!--") {
				rawStr = strings.ReplaceAll(rawStr, "&", "&amp;")
			}
			buf.WriteString(rawStr)

		case xhtml.DoctypeToken:
			buf.Write(z.Raw())
		}
	}

	parsedRoot, err := xhtml.ParseWithOptions(
		strings.NewReader(buf.String()),
		xhtml.ParseOptionEnableScripting(false),
	)
	if err != nil {
		if strings.Contains(err.Error(), "open stack of elements exceeds") {
			return nil, &DepthLimitError{Limit: min(maxDepth, 512)}
		}
		return nil, err
	}

	doc := newDocument()
	doc.hasContent = hasContent
	doc.malformedTable = table.malformed
	doc.malformedTableWithCommts = table.comments

	// Iteratively transfer *xhtml.Node tree into arena Document, enforcing depth.
	type copyFrame struct {
		src    *xhtml.Node
		parent NodeID
		depth  int
	}
	stack := make([]copyFrame, 0, 64)
	for child := parsedRoot.LastChild; child != nil; child = child.PrevSibling {
		stack = append(stack, copyFrame{src: child, parent: rootNode, depth: 1})
	}

	explicitHead := NoNode
	rootHTMLApplied := false
	rootBodyApplied := false
	var textBuilders map[NodeID]*strings.Builder

	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.depth > maxDepth {
			return nil, &DepthLimitError{Limit: maxDepth}
		}

		n := f.src
		switch n.Type {
		case xhtml.DoctypeNode:
			if doc.doctype == "" {
				doc.doctype = formatDoctype(n)
			}
		case xhtml.TextNode:
			appendText(doc, &textBuilders, f.parent, n.Data)
		case xhtml.CommentNode:
			if rest, ok := strings.CutPrefix(n.Data, piPrefix); ok {
				if idx, err := strconv.Atoi(rest); err == nil && idx >= 0 && idx < len(pis) {
					entry := pis[idx]
					id := doc.push(newPINode(entry.target, entry.data))
					doc.insert(f.parent, NoNode, id)
					continue
				}
			}
			if rest, ok := strings.CutPrefix(n.Data, fosterPrefix); ok {
				if idx, err := strconv.Atoi(rest); err == nil && idx >= 0 && idx < len(fosterTexts) {
					appendText(doc, &textBuilders, f.parent, fosterTexts[idx])
					continue
				}
			}
			id := doc.push(newTextNode("#comment", n.Data))
			doc.insert(f.parent, NoNode, id)
		case xhtml.ElementNode:
			tag := n.Data
			if orig, ok := strings.CutPrefix(tag, compatPrefix); ok {
				tag = orig
			}
			nd := newNode(tag)
			explicit := false
			for _, a := range n.Attr {
				if a.Namespace == "" && a.Key == explicitAttr {
					explicit = true
					continue
				}
				if a.Namespace == "" && a.Key == attrsRefAttr {
					if idx, err := strconv.Atoi(a.Val); err == nil && idx >= 0 && idx < len(savedAttrs) {
						nd.attrs = append(nd.attrs, savedAttrs[idx]...)
					}
					continue
				}
				nd.attrs = append(nd.attrs, [2]string{attrKey(a), a.Val})
			}
			if !rootHTMLApplied && tag == "html" && f.parent == rootNode {
				rootHTMLApplied = true
				if len(htmlAttrs) > 0 {
					nd.attrs = htmlAttrs
				}
			}
			if !rootBodyApplied && tag == "body" && f.parent != NoNode && doc.nodes[f.parent].tag == "html" {
				rootBodyApplied = true
				if len(bodyAttrs) > 0 {
					nd.attrs = bodyAttrs
				}
			}
			if !explicit && (tag == "tbody" || tag == "colgroup" || tag == "head" || tag == "body") {
				nd.implicit = true
			}
			id := doc.push(nd)
			parent := f.parent
			if explicit && tag == "head" && doc.nodes[parent].tag == "html" {
				explicitHead = id
			}
			if explicit && tag == "noscript" && explicitHead != NoNode && doc.nodes[parent].tag == "body" {
				parent = explicitHead
			}
			doc.insert(parent, NoNode, id)
			for child := n.LastChild; child != nil; child = child.PrevSibling {
				stack = append(stack, copyFrame{src: child, parent: id, depth: f.depth + 1})
			}
		}
	}

	for id, b := range textBuilders {
		doc.nodes[id].text = b.String()
	}

	restoreStructure(doc, bodySeen)
	if err := doc.verifyDepth(maxDepth); err != nil {
		return nil, err
	}
	return doc, nil
}

func appendText(doc *Document, builders *map[NodeID]*strings.Builder, parent NodeID, text string) {
	tag := "#text"
	if ptag := doc.nodes[parent].tag; ptag == "style" || ptag == "script" {
		tag = "#cdata-section"
	}
	if prev := doc.nodes[parent].last; prev != NoNode && doc.nodes[prev].tag == tag {
		if *builders == nil {
			*builders = make(map[NodeID]*strings.Builder)
		}
		b, ok := (*builders)[prev]
		if !ok {
			b = &strings.Builder{}
			b.WriteString(doc.nodes[prev].text)
			doc.nodes[prev].text = ""
			(*builders)[prev] = b
		}
		b.WriteString(text)
		return
	}
	id := doc.push(newTextNode(tag, text))
	doc.insert(parent, NoNode, id)
}

func formatDoctype(n *xhtml.Node) string {
	var pub, sys string
	for _, a := range n.Attr {
		switch a.Key {
		case "public":
			pub = a.Val
		case "system":
			sys = a.Val
		}
	}
	suffix := ""
	if pub != "" {
		if sys == "" {
			suffix = fmt.Sprintf(` PUBLIC "%s"`, pub)
		} else {
			suffix = fmt.Sprintf(` PUBLIC "%s" "%s"`, pub, sys)
		}
	} else if sys != "" {
		suffix = fmt.Sprintf(` SYSTEM "%s"`, sys)
	}
	return fmt.Sprintf("<!DOCTYPE %s%s>", n.Data, suffix)
}

func restoreStructure(doc *Document, bodySeen bool) {
	// Libxml does not synthesize tbody/colgroup or an empty head.
	for i := 1; i < len(doc.nodes); i++ {
		id := NodeID(i)
		node := &doc.nodes[id]
		if node.implicit && (node.tag == "tbody" || node.tag == "colgroup") {
			parent := node.parent
			if parent != NoNode {
				for doc.nodes[id].first != NoNode {
					doc.insert(parent, id, doc.nodes[id].first)
				}
				doc.detach(id)
			}
		} else if node.implicit &&
			node.first == NoNode &&
			len(node.attrs) == 0 &&
			(node.tag == "head" || (node.tag == "body" && !bodySeen)) {
			doc.detach(id)
		}
	}

	htmlID := NoNode
	for cur := doc.nodes[rootNode].first; cur != NoNode; cur = doc.nodes[cur].next {
		if !doc.nodes[cur].isPI && doc.nodes[cur].tag == "html" {
			htmlID = cur
			break
		}
	}
	if htmlID == NoNode {
		return
	}
	bodyID := NoNode
	for cur := doc.nodes[htmlID].first; cur != NoNode; cur = doc.nodes[cur].next {
		if !doc.nodes[cur].isPI && doc.nodes[cur].tag == "body" {
			bodyID = cur
			break
		}
	}
	if bodyID == NoNode {
		return
	}

	var misplaced []NodeID
	for cur := doc.nodes[rootNode].first; cur != NoNode; cur = doc.nodes[cur].next {
		node := &doc.nodes[cur]
		if node.tag == "#comment" || (node.isPI && node.tag != "xml") {
			misplaced = append(misplaced, cur)
		}
	}
	before := doc.nodes[bodyID].first
	for _, id := range misplaced {
		doc.insert(bodyID, before, id)
	}
}
