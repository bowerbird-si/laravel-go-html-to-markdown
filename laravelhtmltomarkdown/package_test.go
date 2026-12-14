package laravelhtmltomarkdown_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
	"github.com/bowerbird-si/laravel-go-html-to-markdown/laravelhtmltomarkdown"
)

type mentionConverter struct{}

func (mentionConverter) SupportedTags() []string { return []string{"mention"} }
func (mentionConverter) Convert(e htmltomarkdown.Element, _ *htmltomarkdown.ConversionContext) (string, error) {
	return "@" + e.Value(), nil
}

func newApp(t *testing.T, pkg *laravelhtmltomarkdown.Package, env map[string]string) *laraveltest.Client {
	t.Helper()
	opts := laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/convert", func(r *web.Request) *web.Response {
					var body struct {
						HTML string `json:"html"`
					}
					if err := r.JSONInto(&body); err != nil {
						return web.Fail(err)
					}
					md, err := laravelhtmltomarkdown.Convert(r.Context(), body.HTML)
					if err != nil {
						if errors.Is(err, htmltomarkdown.ErrInputTooLarge) {
							resp := web.Text(err.Error())
							resp.Status = http.StatusRequestEntityTooLarge
							return resp
						}
						if errors.Is(err, htmltomarkdown.ErrDepthLimit) {
							resp := web.Text(err.Error())
							resp.Status = http.StatusUnprocessableEntity
							return resp
						}
						return web.Fail(err)
					}
					return web.Text(md)
				})
				route.Get("/config", func(r *web.Request) *web.Response {
					cfg := laravelhtmltomarkdown.ConfigFrom(r.Context())
					style, _ := cfg.Options.GetOption("header_style")
					return web.JSON(map[string]any{
						"header_style":    style,
						"tables":          cfg.Tables,
						"max_depth":       cfg.Options.MaxDepth,
						"max_input_bytes": cfg.Options.MaxInputBytes,
					})
				})
			},
		},
	}
	var testOpts []laraveltest.Option
	if len(env) > 0 {
		testOpts = append(testOpts, laraveltest.Env(env))
	}
	return laraveltest.New(t, opts, testOpts...)
}

func TestDefaultRegistrationAndConversion(t *testing.T) {
	t.Parallel()

	app := newApp(t, laravelhtmltomarkdown.New(), nil)
	app.PostJSON("/api/convert", map[string]string{
		"html": "<h1>Field notes</h1><p>Bring a <strong>pencil</strong>.</p>",
	}).AssertOK().AssertSee("Field notes\n===========\n\nBring a **pencil**.")

	app.Get("/api/config").AssertOK().
		AssertSee(`"header_style":"setext"`).
		AssertSee(`"tables":false`)
}

func TestConfigureCallbackAndEnvVars(t *testing.T) {
	t.Parallel()

	app := newApp(t, laravelhtmltomarkdown.New(func(cfg *laravelhtmltomarkdown.Config) {
		cfg.Converters = append(cfg.Converters, mentionConverter{})
	}), map[string]string{
		"HTML_TO_MARKDOWN_HEADER_STYLE":       "atx",
		"HTML_TO_MARKDOWN_TABLES":             "true",
		"HTML_TO_MARKDOWN_TABLE_CAPTION_SIDE": "bottom",
		"HTML_TO_MARKDOWN_MAX_INPUT_BYTES":    "4096",
		"HTML_TO_MARKDOWN_MAX_DEPTH":          "64",
	})

	app.PostJSON("/api/convert", map[string]string{
		"html": "<h1>Notes</h1><p>Ping <mention>oak</mention></p><table><caption>Cap</caption><tr><th>K</th></tr><tr><td>V</td></tr></table>",
	}).AssertOK().AssertSee("# Notes\n\nPing @oak\n\n| K |\n|---|\n| V |\n\nCap")

	// Oversized payload triggers 413 via ErrInputTooLarge.
	app.PostJSON("/api/convert", map[string]string{
		"html": "<p>" + strings.Repeat("a", 5000) + "</p>",
	}).AssertStatus(http.StatusRequestEntityTooLarge)
}

func TestInvalidConfigFailsStartup(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		pkg  *laravelhtmltomarkdown.Package
		env  map[string]string
	}{
		{
			name: "nil package",
			pkg:  (*laravelhtmltomarkdown.Package)(nil),
		},
		{
			name: "invalid header_style env",
			pkg:  laravelhtmltomarkdown.New(),
			env:  map[string]string{"HTML_TO_MARKDOWN_HEADER_STYLE": "invalid"},
		},
		{
			name: "invalid table_caption_side env",
			pkg:  laravelhtmltomarkdown.New(),
			env:  map[string]string{"HTML_TO_MARKDOWN_TABLE_CAPTION_SIDE": "left"},
		},
		{
			name: "invalid max_depth env",
			pkg:  laravelhtmltomarkdown.New(),
			env:  map[string]string{"HTML_TO_MARKDOWN_MAX_DEPTH": "0"},
		},
		{
			name: "invalid max_input_bytes env zero",
			pkg:  laravelhtmltomarkdown.New(),
			env:  map[string]string{"HTML_TO_MARKDOWN_MAX_INPUT_BYTES": "0"},
		},
		{
			name: "invalid max_input_bytes env negative",
			pkg:  laravelhtmltomarkdown.New(),
			env:  map[string]string{"HTML_TO_MARKDOWN_MAX_INPUT_BYTES": "-5"},
		},
		{
			name: "invalid max_input_bytes config negative",
			pkg: laravelhtmltomarkdown.New(func(cfg *laravelhtmltomarkdown.Config) {
				cfg.Options.SetMaxInputBytes(-5)
			}),
		},
		{
			name: "nil custom converter",
			pkg: laravelhtmltomarkdown.New(func(cfg *laravelhtmltomarkdown.Config) {
				cfg.Converters = []htmltomarkdown.Converter{nil}
			}),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{tc.pkg},
				Env:      config.NewEnv(tc.env),
			})
			if err == nil {
				t.Fatalf("%s: expected startup error, got nil", tc.name)
			}
		})
	}
}
