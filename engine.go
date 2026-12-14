package htmltomarkdown

import (
	"errors"
	"maps"
	"strings"
)

// ConverterKind classifies a [Converter] in place of PHP's instanceof checks,
// allowing custom wrappers to inherit raw-HTML and block-boundary decisions.
type ConverterKind int

const (
	// ConverterKindStandard is the default classification for regular converters.
	ConverterKindStandard ConverterKind = iota
	// ConverterKindDefault classifies fallback converters behaving like [DefaultConverter].
	ConverterKindDefault
	// ConverterKindDiv classifies converters behaving like [DivConverter].
	ConverterKindDiv
	// ConverterKindLink classifies converters behaving like [LinkConverter].
	ConverterKindLink
)

// Converter is the Go equivalent of League\HTMLToMarkdown\Converter\ConverterInterface.
// Implementations must be safe for concurrent use across goroutines when
// registered on a shared [HtmlConverter].
type Converter interface {
	// SupportedTags returns the lowercase HTML tags or pseudo-tags (such as
	// "#text", "#comment", or "_default") handled by this converter.
	// PHP equivalent: ConverterInterface::getSupportedTags.
	SupportedTags() []string

	// Convert converts element (whose children have already been visited) to
	// Markdown. PHP equivalent: ConverterInterface::convert.
	Convert(element Element, ctx *ConversionContext) (string, error)
}

// KindedConverter is an optional extension interface for [Converter]
// implementations that wrap or replace [DefaultConverter], [DivConverter], or
// [LinkConverter]. Returning the wrapped converter's [ConverterKind] ensures
// raw-HTML and block-boundary rules match PHP's instanceof hierarchy.
type KindedConverter interface {
	Converter
	Kind() ConverterKind
}

// PreConverter is an optional extension interface matching PHP's
// League\HTMLToMarkdown\Converter\PreConverterInterface. PreConvert runs before
// an element's children are inspected or visited.
type PreConverter interface {
	Converter
	PreConvert(element *ElementMut, ctx *ConversionContext) error
}

func converterKindOf(c Converter) ConverterKind {
	if k, ok := c.(KindedConverter); ok {
		return k.Kind()
	}
	return ConverterKindStandard
}

// Environment holds the converter registry and [Configuration], matching
// League\HTMLToMarkdown\Environment. When multiple converters claim the same
// tag, the last registration wins.
type Environment struct {
	config     *Configuration
	converters map[string]Converter
	fallback   Converter
}

// NewEnvironment creates an [Environment] with only [DefaultConverter]
// registered. PHP equivalent: new Environment($config).
func NewEnvironment(config *Configuration) *Environment {
	if config == nil {
		config = DefaultConfiguration()
	} else {
		config = config.Clone()
	}
	return &Environment{
		config:     config,
		converters: make(map[string]Converter),
		fallback:   DefaultConverter{},
	}
}

// CreateDefaultEnvironment creates an [Environment] with all 16 default
// converters registered (all built-ins except opt-in [TableConverter]).
// PHP equivalent: Environment::createDefaultEnvironment.
func CreateDefaultEnvironment(config *Configuration) *Environment {
	env := NewEnvironment(config)
	env.AddConverter(BlockquoteConverter{}).
		AddConverter(CodeConverter{}).
		AddConverter(CommentConverter{}).
		AddConverter(DivConverter{}).
		AddConverter(EmphasisConverter{}).
		AddConverter(HardBreakConverter{}).
		AddConverter(HeaderConverter{}).
		AddConverter(HorizontalRuleConverter{}).
		AddConverter(ImageConverter{}).
		AddConverter(LinkConverter{}).
		AddConverter(ListBlockConverter{}).
		AddConverter(ListItemConverter{}).
		AddConverter(ParagraphConverter{}).
		AddConverter(PreformattedConverter{}).
		AddConverter(TextConverter{})
	return env
}

// Clone returns an independent copy of e.
func (e *Environment) Clone() *Environment {
	if e == nil {
		return CreateDefaultEnvironment(DefaultConfiguration())
	}
	return &Environment{
		config:     e.config.Clone(),
		converters: maps.Clone(e.converters),
		fallback:   e.fallback,
	}
}

// AddConverter registers converter for every tag in converter.SupportedTags().
// The last registration wins. PHP equivalent: Environment::addConverter.
func (e *Environment) AddConverter(converter Converter) *Environment {
	if converter == nil {
		return e
	}
	if e.converters == nil {
		e.converters = make(map[string]Converter)
	}
	for _, tag := range converter.SupportedTags() {
		if tag == "_default" {
			e.fallback = converter
		} else {
			e.converters[tag] = converter
		}
	}
	return e
}

// ConverterForTag returns the converter registered for tag, falling back to the
// "_default" converter. PHP equivalent: Environment::getConverterByTag.
func (e *Environment) ConverterForTag(tag string) Converter {
	if e != nil {
		if c, ok := e.converters[tag]; ok {
			return c
		}
		if e.fallback != nil {
			return e.fallback
		}
	}
	return DefaultConverter{}
}

// Config returns e's mutable [Configuration]. PHP equivalent: Environment::getConfig.
func (e *Environment) Config() *Configuration {
	if e.config == nil {
		e.config = DefaultConfiguration()
	}
	return e.config
}

type tableState struct {
	rowWritten bool
	alignments []string
	caption    string
	hasCaption bool
}

// ConversionContext carries per-call configuration and traversal scratch state.
// Scratch state is isolated to a single [HtmlConverter.Convert] call so a shared
// [HtmlConverter] is safe for concurrent use.
type ConversionContext struct {
	config     *Configuration
	removed    map[string]struct{}
	flattens   bool
	keepsCode  bool
	afterRaw   bool
	cleanTable bool
	inline     bool

	listStyle    string
	hasListStyle bool
	tables       map[NodeID]*tableState
}

// Config returns the active conversion's [Configuration], including custom keys.
// Treat the returned Configuration as read-only inside [Converter] and
// [PreConverter] callbacks when sharing an [*HtmlConverter] across goroutines.
// PHP equivalent: ConfigurationAwareInterface.
func (c *ConversionContext) Config() *Configuration {
	return c.config
}

// IsRemoved reports whether tag is listed in the "remove_nodes" option.
func (c *ConversionContext) IsRemoved(tag string) bool {
	_, ok := c.removed[tag]
	return ok
}

// CannotBeFenced reports whether the current position cannot recognize fenced
// Markdown code blocks.
func (c *ConversionContext) CannotBeFenced() bool {
	return c.keepsCode || c.inline
}

func (c *ConversionContext) keepInlineCode(e Element) bool {
	return c.afterRaw || c.keepsCode || (c.flattens && !c.cleanTable && e.insideTable())
}

func (c *ConversionContext) tableStateFor(id NodeID) *tableState {
	if c.tables == nil {
		c.tables = make(map[NodeID]*tableState)
	}
	st, ok := c.tables[id]
	if !ok {
		st = &tableState{}
		c.tables[id] = st
	}
	return st
}

// HtmlConverter is the main entry point, corresponding to
// League\HTMLToMarkdown\HtmlConverter.
//
// Once configured, [HtmlConverter.Convert] is safe for concurrent use across
// goroutines and resets per-document state on every call. Mutating options or
// registering converters should be done before sharing the converter.
type HtmlConverter struct {
	env *Environment
}

// New creates an [HtmlConverter] with League's default options and converters.
// PHP equivalent: new HtmlConverter().
func New() *HtmlConverter {
	return NewWithEnvironment(CreateDefaultEnvironment(DefaultConfiguration()))
}

// NewWithOptions creates an [HtmlConverter] overlaying options onto League's
// defaults. PHP equivalent: new HtmlConverter($options).
func NewWithOptions(options Options) *HtmlConverter {
	c := New()
	c.env.Config().Merge(options)
	return c
}

// NewWithEnvironment creates an [HtmlConverter] using a clone of env.
// PHP equivalent: new HtmlConverter($environment).
func NewWithEnvironment(env *Environment) *HtmlConverter {
	return &HtmlConverter{env: env.Clone()}
}

// SetOptions shallowly updates options on c's configuration.
// PHP equivalent: HtmlConverter::setOptions.
func (c *HtmlConverter) SetOptions(options Options) *HtmlConverter {
	cfg := c.Environment().Config()
	for k, v := range options {
		cfg.SetOption(k, v)
	}
	return c
}

// Environment returns c's mutable [Environment]. PHP equivalent: getEnvironment.
func (c *HtmlConverter) Environment() *Environment {
	if c.env == nil {
		c.env = CreateDefaultEnvironment(DefaultConfiguration())
	}
	return c.env
}

// Config returns c's mutable [Configuration]. PHP equivalent: getConfig.
func (c *HtmlConverter) Config() *Configuration {
	return c.Environment().Config()
}

// Convert converts an HTML fragment or document into Markdown.
// PHP equivalent: HtmlConverter::convert / __invoke.
//
// The converter remains reusable after returning an error.
func (c *HtmlConverter) Convert(html string) (string, error) {
	var env *Environment
	if c != nil {
		env = c.env
	}
	if env == nil {
		env = CreateDefaultEnvironment(DefaultConfiguration())
	}
	cfg := env.config
	if cfg == nil {
		cfg = DefaultConfiguration()
	}
	maxDepth, maxInputBytes := cfg.limits()
	if maxInputBytes >= 0 && len(html) > maxInputBytes {
		return "", &InputTooLargeError{Limit: maxInputBytes, Actual: len(html)}
	}
	if asciiTrim(html) == "" {
		return "", nil
	}
	doc, err := parseHTML(html, maxDepth)
	if err != nil {
		return "", err
	}
	if !doc.hasContent {
		return "", ErrInvalidHTML
	}
	rootID := NoNode
	for cur := doc.nodes[rootNode].first; cur != NoNode; cur = doc.nodes[cur].next {
		if !doc.nodes[cur].isPI && doc.nodes[cur].tag == "html" {
			rootID = cur
			break
		}
	}
	if rootID == NoNode {
		return "", ErrInvalidHTML
	}

	removeRaw, err := cfg.stringOption("remove_nodes", "")
	if err != nil {
		return "", err
	}
	removed := make(map[string]struct{})
	for _, part := range strings.Split(removeRaw, " ") {
		if part != "" {
			removed[part] = struct{}{}
		}
	}

	flattens := converterKindOf(env.ConverterForTag("td")) != ConverterKindDefault
	ctx := &ConversionContext{
		config:    cfg,
		removed:   removed,
		flattens:  flattens,
		keepsCode: flattens && (doc.malformedTable || (doc.malformedTableWithCommts && cfg.flag("preserve_comments"))),
	}

	if err := walkDocument(env, doc, rootID, ctx, maxDepth, nil); err != nil {
		return "", err
	}

	var saved strings.Builder
	if doc.doctype != "" {
		saved.WriteString(doc.doctype)
		saved.WriteByte('\n')
	}
	saved.WriteString(escapeText(doc.Root().Value()))
	return Sanitize(saved.String()), nil
}

// Sanitize performs League's final post-serialization cleanup pass over
// serialized Markdown (entity decode once, strip leading doctype, wrapper tags,
// and edge newlines). This reverses HTML serialization artifacts and is NOT an
// HTML sanitizer. PHP equivalent: HtmlConverter::sanitize.
func Sanitize(serialized string) string {
	decoded := DecodeEntities(serialized)
	result := decoded
	if tail, ok := strings.CutPrefix(result, "<!DOCTYPE "); ok {
		if idx := strings.IndexByte(tail, '>'); idx > 0 {
			result = tail[idx+1:]
		}
	}
	result = asciiTrim(result)
	for _, tag := range []string{"<html>", "</html>", "<body>", "</body>", "<head>", "</head>", "&#xD;"} {
		if strings.ContainsRune(tag, '/') {
			result = strings.TrimSuffix(result, tag)
		} else {
			result = strings.TrimPrefix(result, tag)
		}
	}
	return strings.Trim(result, "\n\r\x00\x0b")
}

type visitFrame struct {
	exit        bool
	id          NodeID
	previous    NodeID
	depth       int
	tag         string
	leading     string
	wasAfterRaw bool
	startsHTML  bool
	wasClean    bool
	wasInline   bool
}

func walkDocument(env *Environment, doc *Document, root NodeID, ctx *ConversionContext, limit int, peakBytes *int) error {
	queue := []visitFrame{{
		exit:     false,
		id:       root,
		previous: NoNode,
		depth:    1,
	}}
	for len(queue) > 0 {
		v := queue[len(queue)-1]
		queue = queue[:len(queue)-1]

		if !v.exit {
			e := doc.element(v.id)
			if !e.HasParent() {
				continue
			}
			if v.depth > limit {
				return &DepthLimitError{Limit: limit}
			}
			isCode := e.TagName() == "code"
			inPre := e.IsDescendantOf("pre")
			inCode := e.IsDescendantOf("code")
			if ((inPre || inCode) && !isCode) ||
				(isCode && inCode && !inPre && ctx.keepInlineCode(e)) {
				continue
			}
			tag := e.TagName()
			converter := env.ConverterForTag(tag)
			if pre, ok := converter.(PreConverter); ok {
				if err := pre.PreConvert(&ElementMut{
					doc:          doc,
					id:           v.id,
					capturedPrev: v.previous,
				}, ctx); err != nil {
					return wrapConverterErr(err)
				}
			}
			e = Element{doc: doc, id: v.id, capturedPrev: v.previous}
			if !e.HasParent() {
				continue
			}
			kind := converterKindOf(converter)
			wasAfterRaw := ctx.afterRaw
			leading := leadingBlank(env, e, kind, ctx)
			startsHTML := keptHTML(e, kind, ctx) && (htmlBlock(e.TagName()) || canOutputLineBreak(env, e))
			if startsHTML {
				ctx.afterRaw = true
			} else if startsOwnLine(env, e, kind, ctx) {
				ctx.afterRaw = false
			}
			wasClean := ctx.cleanTable
			if tag == "table" {
				ctx.cleanTable = kind != ConverterKindDefault && !ctx.inline && !containsHTML(env, e, ctx)
			}
			wasInline := ctx.inline
			if e.HasChildren() && inlineContents(e, ctx.flattens) {
				ctx.inline = true
			}
			queue = append(queue, visitFrame{
				exit:        true,
				id:          v.id,
				previous:    v.previous,
				tag:         tag,
				leading:     leading,
				wasAfterRaw: wasAfterRaw,
				startsHTML:  startsHTML,
				wasClean:    wasClean,
				wasInline:   wasInline,
			})
			start := len(queue)
			for child := doc.nodes[v.id].first; child != NoNode; child = doc.nodes[child].next {
				queue = append(queue, visitFrame{
					exit:     false,
					id:       child,
					previous: doc.nodes[child].prev,
					depth:    v.depth + 1,
				})
			}
			for i, j := start, len(queue)-1; i < j; i, j = i+1, j-1 {
				queue[i], queue[j] = queue[j], queue[i]
			}
		} else {
			e := Element{doc: doc, id: v.id, capturedPrev: v.previous}
			ctx.cleanTable = v.wasClean
			ctx.inline = v.wasInline
			converter := env.ConverterForTag(v.tag)
			kind := converterKindOf(converter)
			removed := ctx.IsRemoved(v.tag)
			var markdown string
			var err error
			if removed {
				markdown = ""
			} else if v.tag == "code" && !e.IsDescendantOf("pre") && ctx.keepInlineCode(e) {
				markdown = RawHTMLFromCode(rawCode(e, false), false)
			} else {
				markdown, err = converter.Convert(e, ctx)
				if err != nil {
					return wrapConverterErr(err)
				}
			}
			outside := outsideContainer(e, kind)
			if removed {
				ctx.afterRaw = v.wasAfterRaw
			} else if v.startsHTML {
				ctx.afterRaw = true
			} else if (lineBlock(v.tag) || headingOrParagraph(v.tag)) &&
				kind != ConverterKindDefault &&
				!ctx.inline &&
				strings.HasSuffix(markdown, "\n\n") {
				ctx.afterRaw = false
			} else if startsHTMLBlock(markdown) || (kind != ConverterKindDefault && (v.tag == "table" || outside)) {
				ctx.afterRaw = true
			}
			if markdown != "" {
				if v.leading != "" {
					markdown = v.leading + markdown
				}
				if outside {
					markdown += "\n"
				}
			}
			replacement := doc.replace(v.id, markdown)
			if v.previous != NoNode {
				doc.reclaimIfDetached(v.previous)
			}
			if replacement != NoNode && doc.nodes[replacement].next == NoNode {
				doc.reclaimIfDetached(v.id)
			}
			if peakBytes != nil {
				live := 0
				for i := range doc.nodes {
					live += len(doc.nodes[i].text)
				}
				if live > *peakBytes {
					*peakBytes = live
				}
			}
		}
	}
	return nil
}

func wrapConverterErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrInvalidHTML) || errors.Is(err, ErrCoercion) ||
		errors.Is(err, ErrInputTooLarge) || errors.Is(err, ErrDepthLimit) ||
		errors.Is(err, ErrConverter) {
		return err
	}
	return &ConverterError{Message: err.Error(), Err: err}
}

func canOutputLineBreak(env *Environment, e Element) bool {
	stack := e.Children()
	for len(stack) > 0 {
		child := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		tag := child.TagName()
		if tag == "#text" || tag == "code" || tag == "img" {
			continue
		}
		inline := tag == "a" || tag == "b" || tag == "em" || tag == "i" || tag == "strong" ||
			(!strings.HasPrefix(tag, "#") && !htmlBlock(tag) && converterKindOf(env.ConverterForTag(tag)) == ConverterKindDefault)
		if !inline {
			return true
		}
		for c := child.data().first; c != NoNode; c = child.doc.nodes[c].next {
			stack = append(stack, child.doc.element(c))
		}
	}
	return false
}

func containsHTML(env *Environment, e Element, ctx *ConversionContext) bool {
	stack := e.Children()
	for len(stack) > 0 {
		child := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		tag := child.TagName()
		if tag == "#text" {
			continue
		}
		if strings.HasPrefix(tag, "#") ||
			tag == "caption" || tag == "pre" || tag == "table" ||
			keptHTML(child, converterKindOf(env.ConverterForTag(tag)), ctx) {
			return true
		}
		for c := child.data().first; c != NoNode; c = child.doc.nodes[c].next {
			stack = append(stack, child.doc.element(c))
		}
	}
	return false
}

func startsOwnLine(env *Environment, e Element, kind ConverterKind, ctx *ConversionContext) bool {
	if kind == ConverterKindDefault || ctx.inline {
		return false
	}
	tag := e.TagName()
	if lineBlock(tag) {
		return true
	}
	if tag == "li" {
		if p, ok := e.Parent(); ok && listTag(p.TagName()) && startsLine(e) {
			return true
		}
	}
	if tag != "hr" && headingOrParagraph(tag) && ctx.afterRaw && followsBlank(env, e, ctx) {
		return true
	}
	return false
}

func leadingBlank(env *Environment, e Element, kind ConverterKind, ctx *ConversionContext) string {
	tag := e.TagName()
	paragraph := headingOrParagraph(tag)
	if (paragraph && ctx.afterRaw) ||
		(!paragraph && !lineBlock(tag) && !outsideContainer(e, kind)) ||
		kind == ConverterKindDefault ||
		ctx.inline ||
		followsBlank(env, e, ctx) {
		return ""
	}
	if !ctx.afterRaw && (tag == "ol" || tag == "ul" || tag == "li" || tag == "tr") {
		if p, ok := e.Parent(); ok && (p.TagName() == "li" || (listTag(p.TagName()) && startsLine(e))) {
			return ""
		}
	}
	tail, length := siblingEnd(e)
	if length > 0 && tail[length-1] == '\n' {
		return "\n"
	}
	return "\n\n"
}

func followsBlank(env *Environment, e Element, ctx *ConversionContext) bool {
	for node, ok := e, true; ok; node, ok = node.Parent() {
		tail, length := siblingEnd(node)
		if length > 0 {
			return length == 2 && tail[0] == '\n' && tail[1] == '\n'
		}
		parent, hasP := node.Parent()
		if !hasP {
			return true
		}
		kind := converterKindOf(env.ConverterForTag(parent.TagName()))
		if (kind != ConverterKindDefault && kind != ConverterKindDiv) || keptHTML(parent, kind, ctx) {
			return false
		}
	}
	return true
}

func lineBlock(tag string) bool {
	switch tag {
	case "blockquote", "ol", "pre", "table", "ul":
		return true
	default:
		return false
	}
}

func headingOrParagraph(tag string) bool {
	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6", "hr", "p":
		return true
	default:
		return false
	}
}

func keptHTML(e Element, kind ConverterKind, ctx *ConversionContext) bool {
	tag := e.TagName()
	if strings.HasPrefix(tag, "#") || ctx.IsRemoved(tag) {
		return false
	}
	if kind == ConverterKindLink {
		href := e.AttributeOrEmpty("href")
		return (href == "" || href == "0") && !ctx.config.flag("strip_placeholder_links")
	}
	return (kind == ConverterKindDefault || kind == ConverterKindDiv) &&
		!ctx.config.flag("strip_tags") &&
		((tag != "html" && tag != "body") || e.HasAttributes())
}

func outsideContainer(e Element, kind ConverterKind) bool {
	if kind == ConverterKindDefault {
		return false
	}
	switch e.TagName() {
	case "tr":
		return !e.IsDescendantOf("table")
	case "li":
		p, ok := e.Parent()
		return !ok || !listTag(p.TagName())
	default:
		return false
	}
}
