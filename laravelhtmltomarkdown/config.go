package laravelhtmltomarkdown

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
)

// Config holds the Laravel for Go HTML-to-Markdown settings. [New] reads
// HTML_TO_MARKDOWN_* environment variables first, then runs each configure
// callback in order.
type Config struct {
	// Options holds the League-compatible converter configuration and limits.
	// Defaults to [htmltomarkdown.DefaultConfiguration].
	Options *htmltomarkdown.Configuration

	// Tables enables League's opt-in [htmltomarkdown.TableConverter]
	// (HTML_TO_MARKDOWN_TABLES, default false).
	Tables bool

	// Converters registers additional custom converters on the application's
	// [htmltomarkdown.Environment] in order (last registration wins for a tag).
	Converters []htmltomarkdown.Converter
}

// DefaultConfig returns a [Config] populated with League-compatible defaults
// and Tables disabled.
func DefaultConfig() Config {
	return Config{
		Options: htmltomarkdown.DefaultConfiguration(),
		Tables:  false,
	}
}

// Clone returns a copy of c with a cloned [htmltomarkdown.Configuration] and
// converter slice.
func (c Config) Clone() Config {
	return Config{
		Options:    c.Options.Clone(),
		Tables:     c.Tables,
		Converters: slices.Clone(c.Converters),
	}
}

// Validate checks that c's configuration values are valid before starting the
// application.
func (c Config) Validate() error {
	opts := c.Options
	if opts == nil {
		return nil
	}
	if raw, ok := opts.GetOption("header_style"); ok {
		s, isStr := raw.(string)
		if !isStr || (s != string(htmltomarkdown.HeaderStyleSetext) && s != string(htmltomarkdown.HeaderStyleAtx)) {
			return fmt.Errorf("invalid header_style %v: expected %q or %q", raw, htmltomarkdown.HeaderStyleSetext, htmltomarkdown.HeaderStyleAtx)
		}
	}
	if raw, ok := opts.GetOption("table_caption_side"); ok {
		s, isStr := raw.(string)
		if !isStr || (s != string(htmltomarkdown.TableCaptionSideTop) && s != string(htmltomarkdown.TableCaptionSideBottom)) {
			return fmt.Errorf("invalid table_caption_side %v: expected %q, %q, or nil", raw, htmltomarkdown.TableCaptionSideTop, htmltomarkdown.TableCaptionSideBottom)
		}
	}
	if opts.MaxDepth < 0 {
		return fmt.Errorf("invalid MaxDepth %d: must be >= 0", opts.MaxDepth)
	}
	if opts.MaxInputBytes < 0 && opts.MaxInputBytes != htmltomarkdown.UnlimitedInputBytes {
		return fmt.Errorf("invalid MaxInputBytes %d: must be >= 0 or htmltomarkdown.UnlimitedInputBytes", opts.MaxInputBytes)
	}
	for i, conv := range c.Converters {
		if conv == nil {
			return fmt.Errorf("converters[%d] is nil", i)
		}
	}
	return nil
}

// Converter builds an independent [*htmltomarkdown.HtmlConverter] configured
// with c's options, optional [htmltomarkdown.TableConverter], and custom
// converters.
func (c Config) Converter() *htmltomarkdown.HtmlConverter {
	opts := c.Options.Clone()
	env := htmltomarkdown.CreateDefaultEnvironment(opts)
	if c.Tables {
		env.AddConverter(htmltomarkdown.TableConverter{})
	}
	for _, conv := range c.Converters {
		if conv != nil {
			env.AddConverter(conv)
		}
	}
	return htmltomarkdown.NewWithEnvironment(env)
}

func (c *Config) readFrom(env *config.Env) error {
	if c.Options == nil {
		c.Options = htmltomarkdown.DefaultConfiguration()
	}

	if v, ok := env.Lookup("HTML_TO_MARKDOWN_HEADER_STYLE"); ok && strings.TrimSpace(v) != "" {
		c.Options.SetHeaderStyle(htmltomarkdown.HeaderStyle(strings.ToLower(strings.TrimSpace(v))))
	}
	if _, ok := env.Lookup("HTML_TO_MARKDOWN_STRIP_TAGS"); ok {
		c.Options.SetStripTags(env.Bool("HTML_TO_MARKDOWN_STRIP_TAGS", false))
	}
	if _, ok := env.Lookup("HTML_TO_MARKDOWN_STRIP_PLACEHOLDER_LINKS"); ok {
		c.Options.SetStripPlaceholderLinks(env.Bool("HTML_TO_MARKDOWN_STRIP_PLACEHOLDER_LINKS", false))
	}
	if _, ok := env.Lookup("HTML_TO_MARKDOWN_HARD_BREAK"); ok {
		c.Options.SetHardBreak(env.Bool("HTML_TO_MARKDOWN_HARD_BREAK", false))
	}
	if _, ok := env.Lookup("HTML_TO_MARKDOWN_USE_AUTOLINKS"); ok {
		c.Options.SetUseAutolinks(env.Bool("HTML_TO_MARKDOWN_USE_AUTOLINKS", true))
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_BOLD_STYLE"); ok {
		c.Options.SetBoldStyle(v)
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_ITALIC_STYLE"); ok {
		c.Options.SetItalicStyle(v)
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_REMOVE_NODES"); ok {
		c.Options.SetRemoveNodes(v)
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_LIST_ITEM_STYLE"); ok {
		c.Options.SetListItemStyle(v)
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_LIST_ITEM_STYLE_ALTERNATE"); ok {
		c.Options.SetListItemStyleAlternate(v)
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_TABLE_PIPE_ESCAPE"); ok {
		c.Options.SetTablePipeEscape(v)
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_TABLE_CAPTION_SIDE"); ok && strings.TrimSpace(v) != "" {
		side := strings.ToLower(strings.TrimSpace(v))
		switch side {
		case "none", "null":
			c.Options.SetTableCaptionSide(htmltomarkdown.TableCaptionSideNone)
		default:
			c.Options.SetTableCaptionSide(htmltomarkdown.TableCaptionSide(side))
		}
	}
	if _, ok := env.Lookup("HTML_TO_MARKDOWN_TABLES"); ok {
		c.Tables = env.Bool("HTML_TO_MARKDOWN_TABLES", c.Tables)
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_MAX_DEPTH"); ok && strings.TrimSpace(v) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n <= 0 {
			return fmt.Errorf("HTML_TO_MARKDOWN_MAX_DEPTH must be a positive integer, got %q", v)
		}
		c.Options.SetMaxDepth(n)
	}
	if v, ok := env.Lookup("HTML_TO_MARKDOWN_MAX_INPUT_BYTES"); ok && strings.TrimSpace(v) != "" {
		trimmed := strings.TrimSpace(v)
		if strings.EqualFold(trimmed, "unlimited") {
			c.Options.SetMaxInputBytes(htmltomarkdown.UnlimitedInputBytes)
		} else {
			n, err := strconv.Atoi(trimmed)
			if err != nil {
				return fmt.Errorf("HTML_TO_MARKDOWN_MAX_INPUT_BYTES must be a positive integer or \"unlimited\", got %q", v)
			}
			if n <= 0 {
				return errors.New("HTML_TO_MARKDOWN_MAX_INPUT_BYTES must be > 0 or \"unlimited\"")
			}
			c.Options.SetMaxInputBytes(n)
		}
	}
	return nil
}
