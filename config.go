package htmltomarkdown

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	// DefaultMaxDepth is the default maximum DOM depth below the document root,
	// including text nodes.
	DefaultMaxDepth = 512

	// DefaultMaxInputBytes is the default maximum input size in bytes (10 MiB)
	// enforced by [HtmlConverter.Convert] and [ParseDocument].
	DefaultMaxInputBytes = 10 * 1024 * 1024

	// UnlimitedInputBytes disables the input byte cap when assigned to
	// [Configuration.MaxInputBytes] or passed to [Configuration.SetMaxInputBytes].
	UnlimitedInputBytes = -1
)

// Options represents League's dynamic option map (key -> scalar, slice, or nested map).
type Options map[string]any

// HeaderStyle selects how h1 and h2 headings are rendered.
// PHP equivalent: the "header_style" option.
type HeaderStyle string

const (
	// HeaderStyleSetext underlines h1 (=) and h2 (-) headings and uses ATX for h3-h6.
	HeaderStyleSetext HeaderStyle = "setext"
	// HeaderStyleAtx prefixes all heading levels with # characters.
	HeaderStyleAtx HeaderStyle = "atx"
)

// TableCaptionSide selects where [TableConverter] places a table's caption.
// PHP equivalent: the "table_caption_side" option.
type TableCaptionSide string

const (
	// TableCaptionSideTop places the caption above the table (default).
	TableCaptionSideTop TableCaptionSide = "top"
	// TableCaptionSideBottom places the caption below the table.
	TableCaptionSideBottom TableCaptionSide = "bottom"
	// TableCaptionSideNone suppresses table captions (equivalent to PHP null).
	TableCaptionSideNone TableCaptionSide = ""
)

// PreserveComments configures how [CommentConverter] handles HTML comments.
// PHP equivalent: the "preserve_comments" option (false, true, or string[]).
type PreserveComments struct {
	mode     preserveCommentsMode
	selected []string
}

type preserveCommentsMode uint8

const (
	preserveCommentsNone preserveCommentsMode = iota
	preserveCommentsAll
	preserveCommentsSelected
)

// PreserveCommentsNone discards all HTML comments (the default).
func PreserveCommentsNone() PreserveComments {
	return PreserveComments{mode: preserveCommentsNone}
}

// PreserveCommentsAll preserves every HTML comment that browsers will not close early.
func PreserveCommentsAll() PreserveComments {
	return PreserveComments{mode: preserveCommentsAll}
}

// PreserveCommentsSelected preserves only safe HTML comments whose ASCII-trimmed
// body matches one of values.
func PreserveCommentsSelected(values ...string) PreserveComments {
	return PreserveComments{
		mode:     preserveCommentsSelected,
		selected: slices.Clone(values),
	}
}

// Configuration is the Go equivalent of League\HTMLToMarkdown\Configuration.
//
// In addition to League's 14 options and arbitrary custom keys, it enforces
// bounded recursion depth ([Configuration.MaxDepth], default [DefaultMaxDepth])
// and input byte size ([Configuration.MaxInputBytes], default [DefaultMaxInputBytes]).
type Configuration struct {
	options Options
	// MaxDepth bounds DOM nesting depth below the document root, including text
	// nodes. A value <= 0 falls back to [DefaultMaxDepth].
	MaxDepth int
	// MaxInputBytes bounds the byte length of a single HTML input. A value of 0
	// uses [DefaultMaxInputBytes]; use [UnlimitedInputBytes] (< 0) to disable
	// the cap explicitly.
	MaxInputBytes int
}

// DefaultConfiguration returns a [Configuration] populated with League's 13
// default options plus [DefaultMaxDepth] and [DefaultMaxInputBytes].
func DefaultConfiguration() *Configuration {
	return NewConfiguration(Options{
		"header_style":            "setext",
		"suppress_errors":         true,
		"strip_tags":              false,
		"strip_placeholder_links": false,
		"bold_style":              "**",
		"italic_style":            "*",
		"remove_nodes":            "",
		"hard_break":              false,
		"list_item_style":         "-",
		"preserve_comments":       false,
		"use_autolinks":           true,
		"table_pipe_escape":       `\|`,
		"table_caption_side":      "top",
	})
}

// NewConfiguration creates a [Configuration] with only the supplied options
// (without installing League's defaults), matching PHP's new Configuration($options).
func NewConfiguration(options Options) *Configuration {
	return &Configuration{
		options:       cloneOptions(options),
		MaxDepth:      DefaultMaxDepth,
		MaxInputBytes: DefaultMaxInputBytes,
	}
}

// Clone returns a deep copy of c.
func (c *Configuration) Clone() *Configuration {
	if c == nil {
		return DefaultConfiguration()
	}
	return &Configuration{
		options:       cloneOptions(c.options),
		MaxDepth:      c.MaxDepth,
		MaxInputBytes: c.MaxInputBytes,
	}
}

// Merge recursively merges options into c, replacing map keys and corresponding
// slice positions. Matches PHP's Configuration::merge.
func (c *Configuration) Merge(options Options) *Configuration {
	if c.options == nil {
		c.options = Options{}
	}
	mergeMap(c.options, options)
	return c
}

// Replace discards all previous options and installs a deep copy of options.
// Matches PHP's Configuration::replace.
func (c *Configuration) Replace(options Options) *Configuration {
	c.options = cloneOptions(options)
	return c
}

// SetOption sets key to value (supporting custom keys as well as built-in ones).
// Matches PHP's Configuration::setOption.
func (c *Configuration) SetOption(key string, value any) *Configuration {
	if c.options == nil {
		c.options = Options{}
	}
	c.options[key] = cloneValue(value)
	return c
}

// GetOption returns the option stored at key. Missing or nil values return
// (nil, false), matching PHP's Configuration::getOption($key).
func (c *Configuration) GetOption(key string) (any, bool) {
	if c == nil || c.options == nil {
		return nil, false
	}
	v, ok := c.options[key]
	if !ok || v == nil {
		return nil, false
	}
	return cloneValue(v), true
}

// Options returns a deep copy of all options, including explicit nil entries.
// Matches PHP's Configuration::getOption(null).
func (c *Configuration) Options() Options {
	if c == nil {
		return Options{}
	}
	return cloneOptions(c.options)
}

// SetHeaderStyle sets the "header_style" option.
func (c *Configuration) SetHeaderStyle(style HeaderStyle) *Configuration {
	return c.SetOption("header_style", string(style))
}

// SetTableCaptionSide sets the "table_caption_side" option.
// Pass [TableCaptionSideNone] to suppress captions (equivalent to PHP null).
func (c *Configuration) SetTableCaptionSide(side TableCaptionSide) *Configuration {
	if side == TableCaptionSideNone {
		return c.SetOption("table_caption_side", nil)
	}
	return c.SetOption("table_caption_side", string(side))
}

// SetPreserveComments sets the "preserve_comments" option.
func (c *Configuration) SetPreserveComments(selection PreserveComments) *Configuration {
	switch selection.mode {
	case preserveCommentsAll:
		return c.SetOption("preserve_comments", true)
	case preserveCommentsSelected:
		out := make([]any, len(selection.selected))
		for i, v := range selection.selected {
			out[i] = v
		}
		return c.SetOption("preserve_comments", out)
	default:
		return c.SetOption("preserve_comments", false)
	}
}

// SetStripTags sets the "strip_tags" option.
func (c *Configuration) SetStripTags(strip bool) *Configuration {
	return c.SetOption("strip_tags", strip)
}

// SetStripPlaceholderLinks sets the "strip_placeholder_links" option.
func (c *Configuration) SetStripPlaceholderLinks(strip bool) *Configuration {
	return c.SetOption("strip_placeholder_links", strip)
}

// SetHardBreak sets the "hard_break" option.
func (c *Configuration) SetHardBreak(hardBreak bool) *Configuration {
	return c.SetOption("hard_break", hardBreak)
}

// SetUseAutolinks sets the "use_autolinks" option.
func (c *Configuration) SetUseAutolinks(use bool) *Configuration {
	return c.SetOption("use_autolinks", use)
}

// SetBoldStyle sets the "bold_style" option.
func (c *Configuration) SetBoldStyle(style string) *Configuration {
	return c.SetOption("bold_style", style)
}

// SetItalicStyle sets the "italic_style" option.
func (c *Configuration) SetItalicStyle(style string) *Configuration {
	return c.SetOption("italic_style", style)
}

// SetRemoveNodes sets the "remove_nodes" option (space-separated tag names).
func (c *Configuration) SetRemoveNodes(nodes string) *Configuration {
	return c.SetOption("remove_nodes", nodes)
}

// SetListItemStyle sets the "list_item_style" option.
func (c *Configuration) SetListItemStyle(style string) *Configuration {
	return c.SetOption("list_item_style", style)
}

// SetListItemStyleAlternate sets the "list_item_style_alternate" option.
func (c *Configuration) SetListItemStyleAlternate(style string) *Configuration {
	return c.SetOption("list_item_style_alternate", style)
}

// SetTablePipeEscape sets the "table_pipe_escape" option.
func (c *Configuration) SetTablePipeEscape(escape string) *Configuration {
	return c.SetOption("table_pipe_escape", escape)
}

// SetMaxDepth sets [Configuration.MaxDepth].
func (c *Configuration) SetMaxDepth(depth int) *Configuration {
	c.MaxDepth = depth
	return c
}

// SetMaxInputBytes sets [Configuration.MaxInputBytes].
// Use [UnlimitedInputBytes] (< 0) to disable the input byte cap.
func (c *Configuration) SetMaxInputBytes(limit int) *Configuration {
	c.MaxInputBytes = limit
	return c
}

func (c *Configuration) rawOption(key string) (any, bool) {
	if c == nil || c.options == nil {
		return nil, false
	}
	v, ok := c.options[key]
	if !ok || v == nil {
		return nil, false
	}
	return v, true
}

func (c *Configuration) flag(key string) bool {
	v, ok := c.rawOption(key)
	if !ok {
		return false
	}
	return phpTruthy(v)
}

func phpTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != "" && x != "0"
	case int:
		return x != 0
	case int8:
		return x != 0
	case int16:
		return x != 0
	case int32:
		return x != 0
	case int64:
		return x != 0
	case uint:
		return x != 0
	case uint8:
		return x != 0
	case uint16:
		return x != 0
	case uint32:
		return x != 0
	case uint64:
		return x != 0
	case float32:
		return x != 0
	case float64:
		return x != 0
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f != 0
		}
		return x.String() != "" && x.String() != "0"
	case []any:
		return len(x) > 0
	case []string:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	case Options:
		return len(x) > 0
	default:
		return true
	}
}

func (c *Configuration) stringOption(key, fallback string) (string, error) {
	v, ok := c.rawOption(key)
	if !ok {
		return fallback, nil
	}
	return CoerceToString(v)
}

func (c *Configuration) limits() (maxDepth int, maxInputBytes int) {
	maxDepth = DefaultMaxDepth
	if c != nil && c.MaxDepth > 0 {
		maxDepth = c.MaxDepth
	}
	if v, ok := c.rawOption("max_depth"); ok {
		if n, valid := optionInt(v); valid && n > 0 {
			maxDepth = n
		}
	}

	maxInputBytes = DefaultMaxInputBytes
	if c != nil {
		if c.MaxInputBytes < 0 {
			maxInputBytes = UnlimitedInputBytes
		} else if c.MaxInputBytes > 0 {
			maxInputBytes = c.MaxInputBytes
		}
	}
	if v, ok := c.rawOption("max_input_bytes"); ok {
		if n, valid := optionInt(v); valid {
			if n == UnlimitedInputBytes {
				maxInputBytes = UnlimitedInputBytes
			} else if n >= 0 {
				maxInputBytes = n
			}
		}
	}
	return maxDepth, maxInputBytes
}

func optionInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int8:
		return int(x), true
	case int16:
		return int(x), true
	case int32:
		return int(x), true
	case int64:
		if x > math.MaxInt || x < math.MinInt {
			return 0, false
		}
		return int(x), true
	case uint:
		if uint64(x) > math.MaxInt {
			return 0, false
		}
		return int(x), true
	case uint64:
		if x > math.MaxInt {
			return 0, false
		}
		return int(x), true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Trunc(x) != x {
			return 0, false
		}
		if x < float64(math.MinInt) || x >= math.Exp2(float64(strconv.IntSize-1)) {
			return 0, false
		}
		return int(x), true
	case json.Number:
		if n, err := x.Int64(); err == nil && n <= math.MaxInt && n >= math.MinInt {
			return int(n), true
		}
		return 0, false
	default:
		return 0, false
	}
}

// CoerceToString converts a scalar or [fmt.Stringer] option value to a string,
// matching PHP's League\HTMLToMarkdown\Coerce::toString. Slices, maps, and
// non-Stringer structs return [ErrCoercion].
func CoerceToString(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "", nil
	case bool:
		if v {
			return "1", nil
		}
		return "", nil
	case string:
		return v, nil
	case int:
		return strconv.Itoa(v), nil
	case int8:
		return strconv.FormatInt(int64(v), 10), nil
	case int16:
		return strconv.FormatInt(int64(v), 10), nil
	case int32:
		return strconv.FormatInt(int64(v), 10), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case uint:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint64:
		return strconv.FormatUint(v, 10), nil
	case float32:
		return formatPHPFloat(float64(v)), nil
	case float64:
		return formatPHPFloat(v), nil
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return strconv.FormatInt(i, 10), nil
		}
		if f, err := v.Float64(); err == nil {
			return formatPHPFloat(f), nil
		}
		return "", ErrCoercion
	case fmt.Stringer:
		return v.String(), nil
	default:
		return "", ErrCoercion
	}
}

// formatPHPFloat reproduces PHP's 14-significant-digit scalar float-to-string cast.
func formatPHPFloat(value float64) string {
	if math.IsNaN(value) {
		return "NAN"
	}
	if math.IsInf(value, 1) {
		return "INF"
	}
	if math.IsInf(value, -1) {
		return "-INF"
	}
	if value == 0 {
		if math.Signbit(value) {
			return "-0"
		}
		return "0"
	}
	scientific := strconv.FormatFloat(value, 'e', 13, 64)
	mantissa, expStr, ok := strings.Cut(scientific, "e")
	if !ok {
		return scientific
	}
	exponent, err := strconv.Atoi(expStr)
	if err != nil {
		return scientific
	}
	if exponent < -4 || exponent >= 14 {
		mantissa = strings.TrimRight(mantissa, "0")
		mantissa = strings.TrimRight(mantissa, ".")
		decimal := ""
		if !strings.ContainsRune(mantissa, '.') {
			decimal = ".0"
		}
		return fmt.Sprintf("%s%sE%+d", mantissa, decimal, exponent)
	}
	digits := max(13-exponent, 0)
	dec := strconv.FormatFloat(value, 'f', digits, 64)
	if strings.ContainsRune(dec, '.') {
		dec = strings.TrimRight(dec, "0")
		dec = strings.TrimRight(dec, ".")
	}
	return dec
}

func cloneOptions(in Options) Options {
	out := make(Options, len(in))
	for k, v := range in {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case Options:
		return cloneOptions(x)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = cloneValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = cloneValue(val)
		}
		return out
	case []string:
		return slices.Clone(x)
	default:
		return v
	}
}

func mergeMap(target map[string]any, other map[string]any) {
	for k, v := range other {
		if old, exists := target[k]; exists {
			target[k] = mergeValue(old, v)
		} else {
			target[k] = cloneValue(v)
		}
	}
}

func mergeValue(target, value any) any {
	if tm, ok := asStringMap(target); ok {
		if vm, ok := asStringMap(value); ok {
			mergeMap(tm, vm)
			return tm
		}
	}
	if ta, ok := asAnySlice(target); ok {
		if va, ok := asAnySlice(value); ok {
			for i, v := range va {
				if i < len(ta) {
					ta[i] = mergeValue(ta[i], v)
				} else {
					ta = append(ta, cloneValue(v))
				}
			}
			return ta
		}
	}
	return cloneValue(value)
}

func asStringMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case Options:
		return m, true
	case map[string]any:
		return m, true
	default:
		return nil, false
	}
}

func asAnySlice(v any) ([]any, bool) {
	switch s := v.(type) {
	case []any:
		return s, true
	case []string:
		out := make([]any, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out, true
	default:
		return nil, false
	}
}
