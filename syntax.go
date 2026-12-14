package htmltomarkdown

import (
	"fmt"
	stdhtml "html"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func isASCIIWhitespace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\x00' || r == '\x0b'
}

func asciiTrim(s string) string {
	return strings.TrimFunc(s, isASCIIWhitespace)
}

func asciiLTrim(s string) string {
	return strings.TrimLeftFunc(s, isASCIIWhitespace)
}

func asciiRTrim(s string) string {
	return strings.TrimRightFunc(s, isASCIIWhitespace)
}

func isSpace(r rune) bool {
	// Match PCRE Unicode \s (which also includes U+180E Mongolian vowel separator).
	return unicode.IsSpace(r) || r == '\u180e'
}

func collapse(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := false
	for _, r := range s {
		if isSpace(r) && r != '\u00a0' && r != '\u2007' && r != '\u202f' {
			if !inSpace {
				b.WriteByte(' ')
			}
			inSpace = true
		} else {
			b.WriteRune(r)
			inSpace = false
		}
	}
	return b.String()
}

func normalizeNewlines(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func escapeXML(s string, attribute bool, out *strings.Builder) {
	for _, r := range s {
		switch r {
		case '&':
			out.WriteString("&amp;")
		case '<':
			out.WriteString("&lt;")
		case '>':
			if !attribute {
				out.WriteString("&gt;")
			} else {
				out.WriteRune(r)
			}
		case '"':
			if attribute {
				out.WriteString("&quot;")
			} else {
				out.WriteRune(r)
			}
		case '\t':
			if attribute {
				out.WriteString("&#x9;")
			} else {
				out.WriteRune(r)
			}
		case '\n':
			if attribute {
				out.WriteString("&#xA;")
			} else {
				out.WriteRune(r)
			}
		case '\r':
			out.WriteString("&#xD;")
		default:
			out.WriteRune(r)
		}
	}
}

func escapeText(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	escapeXML(s, false, &out)
	return out.String()
}

// DecodeEntities decodes one layer of HTML 4.01 named and numeric character
// references, matching PHP's html_entity_decode($input, ENT_QUOTES, 'UTF-8').
func DecodeEntities(input string) string {
	if !strings.ContainsRune(input, '&') {
		return input
	}
	var out strings.Builder
	out.Grow(len(input))
	remaining := input
	for {
		pos := strings.IndexByte(remaining, '&')
		if pos < 0 {
			out.WriteString(remaining)
			return out.String()
		}
		out.WriteString(remaining[:pos])
		remaining = remaining[pos+1:]
		length := 0
		for length < len(remaining) {
			b := remaining[length]
			if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '#' {
				length++
			} else {
				break
			}
		}
		if length < len(remaining) && remaining[length] == ';' {
			if decoded, ok := decodeEntity(remaining[:length]); ok {
				out.WriteRune(decoded)
				remaining = remaining[length+1:]
				continue
			}
		}
		out.WriteByte('&')
	}
}

func decodeEntity(name string) (rune, bool) {
	if len(name) > 0 && name[0] == '#' {
		num := name[1:]
		base := 10
		if len(num) > 0 && (num[0] == 'x' || num[0] == 'X') {
			num = num[1:]
			base = 16
		}
		if num == "" {
			return 0, false
		}
		code, err := strconv.ParseUint(num, base, 32)
		if err != nil {
			return 0, false
		}
		if !(code == 9 || code == 10 || code == 13 || (code >= 32 && code <= 126) || code >= 160) {
			return 0, false
		}
		r := rune(code)
		if !utf8.ValidRune(r) {
			return 0, false
		}
		return r, true
	}
	idx := sort.SearchStrings(html4Entities, name)
	if idx >= len(html4Entities) || html4Entities[idx] != name {
		return 0, false
	}
	switch name {
	case "lang":
		return '\u2329', true
	case "rang":
		return '\u232a', true
	}
	decoded := stdhtml.UnescapeString("&" + name + ";")
	r, size := utf8.DecodeRuneInString(decoded)
	if r == utf8.RuneError || size != len(decoded) {
		return 0, false
	}
	return r, true
}

// HTML 4.01 named character references (sorted lexicographically).
var html4Entities = []string{
	"AElig", "Aacute", "Acirc", "Agrave", "Alpha", "Aring", "Atilde", "Auml", "Beta", "Ccedil", "Chi",
	"Dagger", "Delta", "ETH", "Eacute", "Ecirc", "Egrave", "Epsilon", "Eta", "Euml", "Gamma", "Iacute",
	"Icirc", "Igrave", "Iota", "Iuml", "Kappa", "Lambda", "Mu", "Ntilde", "Nu", "OElig", "Oacute", "Ocirc",
	"Ograve", "Omega", "Omicron", "Oslash", "Otilde", "Ouml", "Phi", "Pi", "Prime", "Psi", "Rho", "Scaron",
	"Sigma", "THORN", "Tau", "Theta", "Uacute", "Ucirc", "Ugrave", "Upsilon", "Uuml", "Xi", "Yacute", "Yuml",
	"Zeta", "aacute", "acirc", "acute", "aelig", "agrave", "alefsym", "alpha", "amp", "and", "ang", "aring",
	"asymp", "atilde", "auml", "bdquo", "beta", "brvbar", "bull", "cap", "ccedil", "cedil", "cent", "chi",
	"circ", "clubs", "cong", "copy", "crarr", "cup", "curren", "dArr", "dagger", "darr", "deg", "delta",
	"diams", "divide", "eacute", "ecirc", "egrave", "empty", "emsp", "ensp", "epsilon", "equiv", "eta",
	"eth", "euml", "euro", "exist", "fnof", "forall", "frac12", "frac14", "frac34", "frasl", "gamma", "ge",
	"gt", "hArr", "harr", "hearts", "hellip", "iacute", "icirc", "iexcl", "igrave", "image", "infin", "int",
	"iota", "iquest", "isin", "iuml", "kappa", "lArr", "lambda", "lang", "laquo", "larr", "lceil", "ldquo",
	"le", "lfloor", "lowast", "loz", "lrm", "lsaquo", "lsquo", "lt", "macr", "mdash", "micro", "middot",
	"minus", "mu", "nabla", "nbsp", "ndash", "ne", "ni", "not", "notin", "nsub", "ntilde", "nu", "oacute",
	"ocirc", "oelig", "ograve", "oline", "omega", "omicron", "oplus", "or", "ordf", "ordm", "oslash",
	"otilde", "otimes", "ouml", "para", "part", "permil", "perp", "phi", "pi", "piv", "plusmn", "pound",
	"prime", "prod", "prop", "psi", "quot", "rArr", "radic", "rang", "raquo", "rarr", "rceil", "rdquo",
	"real", "reg", "rfloor", "rho", "rlm", "rsaquo", "rsquo", "sbquo", "scaron", "sdot", "sect", "shy",
	"sigma", "sigmaf", "sim", "spades", "sub", "sube", "sum", "sup", "sup1", "sup2", "sup3", "supe", "szlig",
	"tau", "there4", "theta", "thetasym", "thinsp", "thorn", "tilde", "times", "trade", "uArr", "uacute",
	"uarr", "ucirc", "ugrave", "uml", "upsih", "upsilon", "uuml", "weierp", "xi", "yacute", "yen", "yuml",
	"zeta", "zwj", "zwnj",
}

func escapeBackticks(s string) string {
	s = normalizeNewlines(s)
	s = strings.ReplaceAll(s, "`", "&#96;")
	return strings.ReplaceAll(s, "\n", " ")
}

func longestRun(s string) int {
	best := 0
	cur := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			cur++
			if cur > best {
				best = cur
			}
		} else {
			cur = 0
		}
	}
	return best
}

func fence(s string) string {
	n := max(longestRun(s)+1, 3)
	return strings.Repeat("`", n)
}

func codeSpan(s string) string {
	if s == "" {
		return ""
	}
	runs := make(map[int]struct{})
	cur := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			cur++
		} else if cur > 0 {
			runs[cur] = struct{}{}
			cur = 0
		}
	}
	if cur > 0 {
		runs[cur] = struct{}{}
	}
	length := 1
	for {
		if _, exists := runs[length]; !exists {
			break
		}
		length++
	}
	delim := strings.Repeat("`", length)
	pad := ""
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") ||
		(strings.HasPrefix(s, " ") && strings.HasSuffix(s, " ") && strings.Trim(s, " ") != "") {
		pad = " "
	}
	return delim + pad + s + pad + delim
}

func destination(url string) string {
	depth := 0
	balanced := true
	for i := 0; i < len(url); i++ {
		switch url[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth < 0 || depth > 3 {
			balanced = false
			break
		}
	}
	if depth != 0 {
		balanced = false
	}
	var out strings.Builder
	out.Grow(len(url))
	for _, r := range url {
		encode := (r >= 0 && r <= ' ') || r == '\x7f' ||
			r == '"' || r == '<' || r == '>' || r == '\\' ||
			r == '`' || r == '[' || r == ']' || r == '*' ||
			(!balanced && (r == '(' || r == ')'))
		if encode {
			fmt.Fprintf(&out, "%%%02X", uint32(r))
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func linkText(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	for _, r := range text {
		switch r {
		case '&':
			out.WriteString("&amp;")
		case '\\':
			out.WriteString("&#92;")
		case '"':
			out.WriteString("&quot;")
		case '<':
			out.WriteString("&lt;")
		case '>':
			out.WriteString("&gt;")
		case '[':
			out.WriteString("&#91;")
		case ']':
			out.WriteString("&#93;")
		case '*':
			out.WriteString("&#42;")
		case '_':
			out.WriteString("&#95;")
		default:
			out.WriteRune(r)
		}
	}
	return escapeBackticks(out.String())
}

func plainLinkText(markdown string) (string, bool) {
	var out strings.Builder
	out.Grow(len(markdown))
	for i := 0; i < len(markdown); {
		r, size := utf8.DecodeRuneInString(markdown[i:])
		i += size
		switch r {
		case '\\':
			if i >= len(markdown) {
				return "", false
			}
			next, nsize := utf8.DecodeRuneInString(markdown[i:])
			i += nsize
			if !strings.ContainsRune("*_[]|\\#", next) {
				return "", false
			}
			out.WriteRune(next)
		case '*', '_', '[', ']', '|', '`', '<', '>', '\n':
			return "", false
		default:
			out.WriteRune(r)
		}
	}
	s := out.String()
	s = strings.ReplaceAll(s, "&#96;", "`")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&amp;", "&")
	return s, true
}

func percentDecoded(url string) []byte {
	out := make([]byte, 0, len(url))
	for i := 0; i < len(url); {
		if url[i] == '%' && i+2 < len(url) {
			a, okA := hexDigit(url[i+1])
			b, okB := hexDigit(url[i+2])
			if okA && okB {
				out = append(out, a*16+b)
				i += 3
				continue
			}
		}
		out = append(out, url[i])
		i++
	}
	return out
}

func hexDigit(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

func htmlBlock(tag string) bool {
	switch tag {
	case "address", "article", "aside", "base", "basefont", "blockquote", "body",
		"caption", "center", "col", "colgroup", "dd", "details", "dialog", "dir",
		"div", "dl", "dt", "fieldset", "figcaption", "figure", "footer", "form",
		"frame", "frameset", "h1", "h2", "h3", "h4", "h5", "h6", "head", "header",
		"hr", "html", "iframe", "legend", "li", "link", "main", "menu", "menuitem",
		"meta", "nav", "noframes", "ol", "optgroup", "option", "p", "param", "pre",
		"script", "search", "section", "source", "style", "summary", "table", "tbody",
		"td", "textarea", "tfoot", "th", "thead", "title", "tr", "track", "ul":
		return true
	default:
		return false
	}
}

func startsHTMLBlock(markdown string) bool {
	s := strings.TrimLeft(markdown, " \t")
	if !strings.HasPrefix(s, "<") {
		return false
	}
	s = s[1:]
	if s == "" {
		return false
	}
	if s[0] == '!' || s[0] == '?' {
		return true
	}
	s = strings.TrimPrefix(s, "/")
	end := 0
	for end < len(s) {
		b := s[end]
		if b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '/' || b == '>' {
			break
		}
		end++
	}
	return htmlBlock(strings.ToLower(s[:end]))
}

func tableTag(tag string) bool {
	switch tag {
	case "caption", "col", "colgroup", "table", "tbody", "td", "tfoot", "th", "thead", "tr":
		return true
	default:
		return false
	}
}

func listTag(tag string) bool {
	return tag == "ol" || tag == "ul"
}

func inlineContents(element Element, flatten bool) bool {
	tag := element.TagName()
	switch tag {
	case "a", "b", "em", "i", "strong", "h1", "h2", "h3", "h4", "h5", "h6", "p", "script", "style", "textarea":
		return true
	}
	if flatten && tableTag(tag) {
		return true
	}
	if tag == "li" {
		p, ok := element.Parent()
		return !ok || !listTag(p.TagName()) || !startsLine(element)
	}
	if listTag(tag) {
		for cur, ok := element, true; ok; cur, ok = cur.Parent() {
			if precedingContent(cur) {
				return false
			}
			if p, hasP := cur.Parent(); hasP && p.TagName() == "li" {
				return true
			}
		}
	}
	return false
}

func startsLine(element Element) bool {
	tail, length := siblingEnd(element)
	if length > 0 && tail[length-1] == '\n' {
		return true
	}
	for i := 0; i < length; i++ {
		if tail[i] != ' ' && tail[i] != '\t' {
			return false
		}
	}
	return true
}

func siblingEnd(element Element) ([2]byte, int) {
	var tail [2]byte
	length := 0
	index := 0
	for cur, ok := element.livePrevious(); ok; cur, ok = cur.livePrevious() {
		if !cur.IsText() {
			continue
		}
		val := cur.data().text
		for i := len(val) - 1; i >= 0 && length < 2; i-- {
			tail[1-length] = val[i]
			length++
		}
		if length == 2 {
			return tail, length
		}
		if index == 100 {
			return [2]byte{' ', ' '}, 2
		}
		index++
	}
	if length == 1 {
		tail[0] = tail[1]
	}
	return tail, length
}

func precedingContent(element Element) bool {
	count := 0
	for cur, ok := element.livePrevious(); ok && count < 101; cur, ok = cur.livePrevious() {
		if !cur.IsText() {
			continue
		}
		if asciiTrim(cur.data().text) != "" {
			return true
		}
		count++
	}
	return false
}

// RawHTMLFromElement preserves an element's canonical opening tag and encoded
// attributes around its converted children.
// PHP equivalent: League\HTMLToMarkdown\RawHtml::fromElement.
func RawHTMLFromElement(element Element) string {
	tag := element.TagName()
	if element.isPI() {
		// Processing-instruction data is emitted verbatim by ChildrenAsString
		// without XML escaping; entity-decoding it would allow encoded markup
		// delimiters (such as ?&gt;&lt;script&gt;) to break out of the PI.
		return element.ChildrenAsString()
	}
	if strings.HasPrefix(tag, "#") {
		return DecodeEntities(element.ChildrenAsString())
	}
	badAttr := false
	for _, attr := range element.data().attrs {
		if strings.ContainsAny(attr[0], "=> \t\n") {
			badAttr = true
			break
		}
	}
	var opening string
	if badAttr {
		opening = "<" + tag + ">"
	} else {
		opening = escapeBackticks(element.opening())
	}
	return opening + element.Value() + "</" + tag + ">"
}

// RawHTMLFromCode encodes code as raw HTML (<code> or <pre>), replacing ASCII
// punctuation with decimal numeric character references and newlines inside
// <pre> with &#10;.
// PHP equivalent: League\HTMLToMarkdown\RawHtml::fromCode.
func RawHTMLFromCode(code string, preformatted bool) string {
	if code == "" {
		return ""
	}
	tag := "code"
	if preformatted {
		tag = "pre"
	}
	normalized := normalizeNewlines(code)
	var out strings.Builder
	out.Grow(len(normalized) + len(tag)*2 + 5)
	out.WriteByte('<')
	out.WriteString(tag)
	out.WriteByte('>')
	for _, r := range normalized {
		if isASCIIPunctuation(r) {
			fmt.Fprintf(&out, "&#%d;", r)
		} else if r == '\n' {
			if preformatted {
				out.WriteString("&#10;")
			}
		} else {
			out.WriteRune(r)
		}
	}
	out.WriteString("</")
	out.WriteString(tag)
	out.WriteByte('>')
	return out.String()
}

func isASCIIPunctuation(r rune) bool {
	return (r >= '!' && r <= '/') ||
		(r >= ':' && r <= '@') ||
		(r >= '[' && r <= '`') ||
		(r >= '{' && r <= '~')
}

func rawCode(element Element, includesPre bool) string {
	var omit []string
	if includesPre {
		omit = []string{"pre", "code"}
	} else {
		omit = []string{"code"}
	}
	return normalizeNewlines(DecodeEntities(element.serialize(omit)))
}
