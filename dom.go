package htmltomarkdown

import (
	"sort"
	"strings"
	"sync"
)

// NodeID is a stable index into a single conversion's [Document] arena.
type NodeID int

const (
	// NoNode indicates the absence of a node handle.
	NoNode NodeID = -1
	// rootNode is the fixed handle of the #document root.
	rootNode NodeID = 0
)

type prefixInfo struct {
	position int
	slashes  int
	last     byte
	hasLast  bool
}

type nodeData struct {
	tag      string
	text     string
	attrs    [][2]string
	parent   NodeID
	first    NodeID
	last     NodeID
	prev     NodeID
	next     NodeID
	implicit bool
	isPI     bool

	hasPrefix   bool
	prefixRev   int
	prefixCache prefixInfo
	revision    int
}

func newNode(tag string) nodeData {
	return nodeData{
		tag:    tag,
		parent: NoNode,
		first:  NoNode,
		last:   NoNode,
		prev:   NoNode,
		next:   NoNode,
	}
}

func newTextNode(tag, text string) nodeData {
	n := newNode(tag)
	n.text = text
	return n
}

func newPINode(target, data string) nodeData {
	n := newNode(target)
	n.text = data
	n.isPI = true
	return n
}

func (n *nodeData) counted() bool {
	return n.tag != "#text" || asciiTrim(n.text) != ""
}

// Document is an arena-backed HTML DOM with stable [NodeID] handles and linked
// siblings. Read-only views may be shared across goroutines. Mutations
// during conversion require exclusive access.
type Document struct {
	prefixMu                 *sync.Mutex // Document copies share the same node storage.
	nodes                    []nodeData
	malformedTable           bool
	malformedTableWithCommts bool
	hasContent               bool
	doctype                  string
}

func newDocument() *Document {
	return &Document{
		prefixMu: new(sync.Mutex),
		nodes:    []nodeData{newNode("#document")},
	}
}

// ParseDocument parses html into a [Document] using [DefaultMaxDepth] and
// [DefaultMaxInputBytes].
func ParseDocument(html string) (*Document, error) {
	return ParseDocumentWithLimits(html, DefaultMaxDepth, DefaultMaxInputBytes)
}

// ParseDocumentWithLimits parses html into a [Document] enforcing maxDepth
// (<= 0 falls back to [DefaultMaxDepth]) and maxInputBytes (0 falls back to
// [DefaultMaxInputBytes], < 0 disables the byte cap).
func ParseDocumentWithLimits(html string, maxDepth, maxInputBytes int) (*Document, error) {
	if maxDepth <= 0 {
		maxDepth = DefaultMaxDepth
	}
	if maxInputBytes == 0 {
		maxInputBytes = DefaultMaxInputBytes
	}
	if maxInputBytes > 0 && len(html) > maxInputBytes {
		return nil, &InputTooLargeError{Limit: maxInputBytes, Actual: len(html)}
	}
	return parseHTML(html, maxDepth)
}

// Root returns the #document root element (parent of the html element).
func (d *Document) Root() Element {
	return d.element(rootNode)
}

// Get returns a read view for id if it belongs to d.
func (d *Document) Get(id NodeID) (Element, bool) {
	if d == nil || id < 0 || int(id) >= len(d.nodes) {
		return Element{}, false
	}
	return d.element(id), true
}

func (d *Document) valid(id NodeID) bool {
	return d != nil && id >= 0 && int(id) < len(d.nodes)
}

func (d *Document) element(id NodeID) Element {
	return Element{
		doc:          d,
		id:           id,
		capturedPrev: d.nodes[id].prev,
	}
}

func (d *Document) push(n nodeData) NodeID {
	id := NodeID(len(d.nodes))
	d.nodes = append(d.nodes, n)
	return id
}

func (d *Document) childIDs(parent NodeID) []NodeID {
	var ids []NodeID
	for cur := d.nodes[parent].first; cur != NoNode; cur = d.nodes[cur].next {
		ids = append(ids, cur)
	}
	return ids
}

func (d *Document) detach(id NodeID) {
	node := &d.nodes[id]
	parent := node.parent
	if parent == NoNode {
		return
	}
	prev := node.prev
	next := node.next
	if prev != NoNode {
		d.nodes[prev].next = next
	} else {
		d.nodes[parent].first = next
	}
	if next != NoNode {
		d.nodes[next].prev = prev
	} else {
		d.nodes[parent].last = prev
	}
	node.parent = NoNode
	node.prev = NoNode
	node.next = NoNode
	node.hasPrefix = false
}

func (d *Document) insert(parent, before, id NodeID) {
	if before == id {
		return
	}
	d.detach(id)
	var prev NodeID
	if before != NoNode {
		prev = d.nodes[before].prev
	} else {
		prev = d.nodes[parent].last
	}
	node := &d.nodes[id]
	node.parent = parent
	node.prev = prev
	node.next = before
	if prev != NoNode {
		d.nodes[prev].next = id
	} else {
		d.nodes[parent].first = id
	}
	if before != NoNode {
		d.nodes[before].prev = id
	} else {
		d.nodes[parent].last = id
	}
}

func (d *Document) replace(id NodeID, markdown string) NodeID {
	parent := d.nodes[id].parent
	if parent == NoNode {
		return NoNode
	}
	next := d.push(newTextNode("#text", markdown))
	d.insert(parent, id, next)
	d.detach(id)
	return next
}

// reclaimIfDetached clears string and attribute storage for a detached subtree iteratively.
func (d *Document) reclaimIfDetached(root NodeID) {
	if !d.valid(root) || d.nodes[root].parent != NoNode {
		return
	}
	stack := []NodeID{root}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node := &d.nodes[id]
		node.text = ""
		node.attrs = nil
		child := node.first
		node.first = NoNode
		node.last = NoNode
		for child != NoNode {
			next := d.nodes[child].next
			d.nodes[child].parent = NoNode
			d.nodes[child].prev = NoNode
			d.nodes[child].next = NoNode
			stack = append(stack, child)
			child = next
		}
	}
}

func (d *Document) verifyDepth(limit int) error {
	type frame struct {
		id    NodeID
		depth int
	}
	stack := []frame{{id: rootNode, depth: 0}}
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if top.depth > limit {
			return &DepthLimitError{Limit: limit}
		}
		for cur := d.nodes[top.id].first; cur != NoNode; cur = d.nodes[cur].next {
			stack = append(stack, frame{id: cur, depth: top.depth + 1})
		}
	}
	return nil
}

func (d *Document) bumpRevision(parent NodeID) {
	if parent != NoNode {
		d.nodes[parent].revision++
	}
}

func (d *Document) precedingPrefix(id NodeID) prefixInfo {
	d.prefixMu.Lock()
	defer d.prefixMu.Unlock()
	node := &d.nodes[id]
	revision := 0
	if node.parent != NoNode {
		revision = d.nodes[node.parent].revision
	}
	var pending []NodeID
	var prefix prefixInfo
	cur := node.prev
	for cur != NoNode {
		cn := &d.nodes[cur]
		if cn.hasPrefix && cn.prefixRev == revision {
			prefix = cn.prefixCache
			break
		}
		pending = append(pending, cur)
		cur = cn.prev
	}
	settled := true
	for i := len(pending) - 1; i >= 0; i-- {
		pid := pending[i]
		cn := &d.nodes[pid]
		if cn.counted() {
			prefix.position++
		}
		if cn.tag == "#text" {
			tail := strings.TrimRight(cn.text, `\`)
			slashes := len(cn.text) - len(tail)
			if len(tail) > 0 {
				prefix.last = tail[len(tail)-1]
				prefix.hasLast = true
				prefix.slashes = slashes
			} else {
				prefix.slashes += slashes
			}
			if settled {
				cn.hasPrefix = true
				cn.prefixRev = revision
				cn.prefixCache = prefix
			}
		} else {
			settled = false
		}
	}
	return prefix
}

// Element is a read-only view of a node in a [Document], corresponding to
// League\HTMLToMarkdown\ElementInterface.
type Element struct {
	doc          *Document
	id           NodeID
	capturedPrev NodeID
}

func (e Element) data() *nodeData {
	return &e.doc.nodes[e.id]
}

// NodeID returns the stable arena handle for e.
func (e Element) NodeID() NodeID {
	return e.id
}

// TagName returns the lowercase tag name, including pseudo-tags such as #text
// and #comment. PHP equivalent: ElementInterface::getTagName.
func (e Element) TagName() string {
	return e.data().tag
}

// Attribute returns the decoded value of attribute name and whether it is present.
// Distinguishes absent attributes from empty-string attributes (such as checked="").
// PHP equivalent: ElementInterface::getAttribute.
func (e Element) Attribute(name string) (string, bool) {
	for _, attr := range e.data().attrs {
		if attr[0] == name {
			return attr[1], true
		}
	}
	return "", false
}

// AttributeOrEmpty returns the decoded value of attribute name or "" if absent.
func (e Element) AttributeOrEmpty(name string) string {
	v, _ := e.Attribute(name)
	return v
}

// HasAttributes reports whether e has any attributes.
// PHP equivalent: ElementInterface::hasAttributes.
func (e Element) HasAttributes() bool {
	return len(e.data().attrs) > 0
}

// Attributes returns a copy of e's attribute name/value pairs in document order.
func (e Element) Attributes() [][2]string {
	attrs := e.data().attrs
	if len(attrs) == 0 {
		return nil
	}
	out := make([][2]string, len(attrs))
	copy(out, attrs)
	return out
}

func (e Element) isPI() bool {
	return e.data().isPI
}

// Value returns the concatenated descendant text without tags or comments,
// matching PHP's DOMNode::$nodeValue / ElementInterface::getValue.
func (e Element) Value() string {
	if e.isPI() || (strings.HasPrefix(e.TagName(), "#") && e.TagName() != "#document") {
		return e.data().text
	}
	var out strings.Builder
	cur := e.data().first
	for cur != NoNode {
		cn := &e.doc.nodes[cur]
		if cn.tag == "#text" || cn.tag == "#cdata-section" {
			out.WriteString(cn.text)
		}
		if cn.first != NoNode {
			cur = cn.first
		} else {
			cur = e.afterSubtree(cur)
		}
	}
	return out.String()
}

func (e Element) afterSubtree(id NodeID) NodeID {
	for id != e.id {
		node := &e.doc.nodes[id]
		if node.next != NoNode {
			return node.next
		}
		if node.parent == NoNode {
			return NoNode
		}
		id = node.parent
	}
	return NoNode
}

// ChildrenAsString returns canonical XML serialization of the whole node
// (opening/closing tags, lexicographically sorted attributes, comments omitted).
// PHP equivalent: ElementInterface::getChildrenAsString (DOMNode::C14N).
func (e Element) ChildrenAsString() string {
	return e.serialize(nil)
}

func (e Element) serialize(omit []string) string {
	type frame struct {
		node    Element
		closing bool
	}
	var out strings.Builder
	frames := []frame{{node: e, closing: false}}
	for len(frames) > 0 {
		top := frames[len(frames)-1]
		frames = frames[:len(frames)-1]
		node := top.node
		tag := node.TagName()
		if node.isPI() {
			out.WriteString("<?")
			out.WriteString(tag)
			if node.data().text != "" {
				out.WriteByte(' ')
				out.WriteString(node.data().text)
			}
			out.WriteString("?>")
			if node.id == e.id {
				out.WriteByte('\n')
			}
			continue
		}
		switch tag {
		case "#text", "#cdata-section":
			escapeXML(node.data().text, false, &out)
		case "#comment":
			// Omitted in C14N.
		default:
			if top.closing {
				out.WriteString("</")
				out.WriteString(tag)
				out.WriteByte('>')
				continue
			}
			omitted := false
			for _, o := range omit {
				if o == tag {
					omitted = true
					break
				}
			}
			if tag != "#document" && !omitted {
				out.WriteString(node.opening())
				frames = append(frames, frame{node: node, closing: true})
			}
			for child := node.data().last; child != NoNode; child = node.doc.nodes[child].prev {
				frames = append(frames, frame{node: node.doc.element(child), closing: false})
			}
		}
	}
	return out.String()
}

func (e Element) opening() string {
	var out strings.Builder
	out.WriteByte('<')
	out.WriteString(e.TagName())
	attrs := e.Attributes()
	sort.Slice(attrs, func(i, j int) bool {
		return attrs[i][0] < attrs[j][0]
	})
	for _, attr := range attrs {
		out.WriteByte(' ')
		out.WriteString(attr[0])
		out.WriteString(`="`)
		escapeXML(attr[1], true, &out)
		out.WriteByte('"')
	}
	out.WriteByte('>')
	return out.String()
}

// Parent returns e's parent element, if attached. PHP equivalent: getParent.
func (e Element) Parent() (Element, bool) {
	p := e.data().parent
	if p == NoNode {
		return Element{}, false
	}
	return e.doc.element(p), true
}

// HasParent reports whether e is attached to a parent node. PHP equivalent: hasParent.
func (e Element) HasParent() bool {
	return e.data().parent != NoNode
}

// Children returns e's direct children in document order. PHP equivalent: getChildren.
func (e Element) Children() []Element {
	var out []Element
	for cur := e.data().first; cur != NoNode; cur = e.doc.nodes[cur].next {
		out = append(out, e.doc.element(cur))
	}
	return out
}

// HasChildren reports whether e has any child nodes. PHP equivalent: hasChildren.
func (e Element) HasChildren() bool {
	return e.data().first != NoNode
}

// NextSibling returns e's live next sibling. PHP equivalent: getNextSibling.
func (e Element) NextSibling() (Element, bool) {
	n := e.data().next
	if n == NoNode {
		return Element{}, false
	}
	return e.doc.element(n), true
}

// PreviousSibling returns e's previous sibling captured when this view was created.
// PHP equivalent: getPreviousSibling.
func (e Element) PreviousSibling() (Element, bool) {
	if e.capturedPrev == NoNode {
		return Element{}, false
	}
	return e.doc.element(e.capturedPrev), true
}

// Next returns the next node in document order (first child, next sibling, or
// next sibling of the nearest ancestor). PHP equivalent: getNext.
func (e Element) Next() (Element, bool) {
	if first, ok := e.firstChild(); ok {
		return first, true
	}
	for cur, ok := e, true; ok; cur, ok = cur.Parent() {
		if sib, hasSib := cur.NextSibling(); hasSib {
			return sib, true
		}
	}
	return Element{}, false
}

// IsText reports whether e is a #text node. PHP equivalent: isText.
func (e Element) IsText() bool {
	return e.TagName() == "#text"
}

// IsBlock reports whether e is one of League's block tags. PHP equivalent: isBlock.
func (e Element) IsBlock() bool {
	switch e.TagName() {
	case "blockquote", "body", "div", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "html", "li", "p", "ol", "ul":
		return true
	default:
		return false
	}
}

// IsWhitespace reports whether e is a #text node containing only ASCII whitespace.
// PHP equivalent: isWhitespace.
func (e Element) IsWhitespace() bool {
	return !e.data().counted()
}

// IsDescendantOf reports whether any strict ancestor of e has a tag in tags.
// Never matches e itself. PHP equivalent: isDescendantOf.
func (e Element) IsDescendantOf(tags ...string) bool {
	for cur, ok := e.Parent(); ok; cur, ok = cur.Parent() {
		tag := cur.TagName()
		for _, target := range tags {
			if tag == target {
				return true
			}
		}
	}
	return false
}

// SiblingPosition returns e's 1-based position among non-whitespace siblings,
// or 0 if detached. PHP equivalent: getSiblingPosition.
func (e Element) SiblingPosition() int {
	if !e.HasParent() {
		return 0
	}
	pos := e.doc.precedingPrefix(e.id).position
	if !e.IsWhitespace() {
		pos++
	}
	return pos
}

// Equals reports whether e and other reference the same node in the same [Document].
// PHP equivalent: equals.
func (e Element) Equals(other Element) bool {
	return e.doc != nil && e.doc == other.doc && e.id == other.id
}

// ListItemLevel counts ancestor <li> elements. PHP equivalent: getListItemLevel.
func (e Element) ListItemLevel() int {
	level := 0
	for cur, ok := e.Parent(); ok; cur, ok = cur.Parent() {
		if cur.TagName() == "li" {
			level++
		}
	}
	return level
}

func (e Element) firstChild() (Element, bool) {
	f := e.data().first
	if f == NoNode {
		return Element{}, false
	}
	return e.doc.element(f), true
}

func (e Element) livePrevious() (Element, bool) {
	p := e.data().prev
	if p == NoNode {
		return Element{}, false
	}
	return e.doc.element(p), true
}

func (e Element) precedingEscape() (int, byte, bool) {
	slashes := 0
	for cur, ok := e, true; ok; cur, ok = cur.Parent() {
		prefix := e.doc.precedingPrefix(cur.id)
		slashes += prefix.slashes
		if prefix.hasLast {
			return slashes, prefix.last, true
		}
	}
	return slashes, 0, false
}

func (e Element) tableID() NodeID {
	for cur, ok := e.Parent(); ok; cur, ok = cur.Parent() {
		if cur.TagName() == "table" {
			return cur.id
		}
	}
	return NoNode
}

func (e Element) insideTable() bool {
	for cur, ok := e.Parent(); ok; cur, ok = cur.Parent() {
		if tableTag(cur.TagName()) {
			return true
		}
	}
	return false
}

// ElementMut is a mutable view passed to [PreConverter.PreConvert] hooks.
type ElementMut struct {
	doc          *Document
	id           NodeID
	capturedPrev NodeID
}

// NodeID returns the stable identity of the node being pre-converted.
func (m *ElementMut) NodeID() NodeID {
	return m.id
}

// AsElement returns the read-only [Element] view for the current node.
func (m *ElementMut) AsElement() Element {
	return Element{
		doc:          m.doc,
		id:           m.id,
		capturedPrev: m.capturedPrev,
	}
}

// Get returns a read-only [Element] view for any node handle in this document.
func (m *ElementMut) Get(id NodeID) (Element, bool) {
	return m.doc.Get(id)
}

// SnapshotChildren returns a slice of direct child handles in document order.
func (m *ElementMut) SnapshotChildren() []NodeID {
	return m.doc.childIDs(m.id)
}

// NextSiblingID returns the live next sibling handle, if any.
func (m *ElementMut) NextSiblingID() (NodeID, bool) {
	n := m.doc.nodes[m.id].next
	if n == NoNode {
		return NoNode, false
	}
	return n, true
}

// ReparentChildrenFrom appends source's direct children in order onto m.
func (m *ElementMut) ReparentChildrenFrom(source NodeID) {
	if source == m.id || !m.doc.valid(source) {
		return
	}
	for _, cid := range m.doc.childIDs(source) {
		m.ReparentNodeInto(cid, m.id)
	}
}

// ReparentNodeInto moves node to the end of newParent's children, ignoring moves
// that would introduce a cycle or target a pseudo-node.
func (m *ElementMut) ReparentNodeInto(node, newParent NodeID) {
	if node == rootNode || !m.doc.valid(node) {
		return
	}
	parent, ok := m.doc.Get(newParent)
	if !ok {
		return
	}
	if strings.HasPrefix(parent.TagName(), "#") || node == newParent {
		return
	}
	for cur, hasP := parent.Parent(); hasP; cur, hasP = cur.Parent() {
		if cur.id == node {
			return
		}
	}
	m.doc.bumpRevision(m.doc.nodes[node].parent)
	m.doc.bumpRevision(newParent)
	m.doc.insert(newParent, NoNode, node)
}

// Detach unlinks node from its parent while keeping its handle valid.
func (m *ElementMut) Detach(node NodeID) {
	if !m.doc.valid(node) {
		return
	}
	m.doc.bumpRevision(m.doc.nodes[node].parent)
	m.doc.detach(node)
}

// ReplaceText replaces node with a fresh #text node containing text.
func (m *ElementMut) ReplaceText(node NodeID, text string) {
	if !m.doc.valid(node) {
		return
	}
	m.doc.bumpRevision(m.doc.nodes[node].parent)
	m.doc.replace(node, text)
}
