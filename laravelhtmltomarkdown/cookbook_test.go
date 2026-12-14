package laravelhtmltomarkdown_test

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
	"github.com/bowerbird-si/laravel-go-html-to-markdown/laravelhtmltomarkdown"
)

type calloutDivConverter struct{}

func (calloutDivConverter) SupportedTags() []string { return []string{"div"} }
func (calloutDivConverter) Kind() htmltomarkdown.ConverterKind {
	return htmltomarkdown.ConverterKindDiv
}

func (calloutDivConverter) PreConvert(e *htmltomarkdown.ElementMut, _ *htmltomarkdown.ConversionContext) error {
	for _, id := range e.SnapshotChildren() {
		if child, ok := e.Get(id); ok && child.TagName() == "span" && child.AttributeOrEmpty("data-ignore") == "1" {
			e.Detach(id)
		}
	}
	return nil
}

func (calloutDivConverter) Convert(e htmltomarkdown.Element, ctx *htmltomarkdown.ConversionContext) (string, error) {
	if e.AttributeOrEmpty("class") == "callout" {
		return "> " + strings.TrimSpace(e.Value()) + "\n\n", nil
	}
	return htmltomarkdown.DivConverter{}.Convert(e, ctx)
}

func TestCookbookRecipes(t *testing.T) {
	t.Parallel()

	t.Run("article defaults", func(t *testing.T) {
		t.Parallel()
		html := "<h1>Field notes</h1><p>Bring a <strong>pencil</strong>.</p>"
		md, err := htmltomarkdown.New().Convert(html)
		if err != nil {
			t.Fatal(err)
		}
		want := "Field notes\n===========\n\nBring a **pencil**."
		if md != want {
			t.Fatalf("got %q, want %q", md, want)
		}
	})

	t.Run("atx headings and opt-in tables", func(t *testing.T) {
		t.Parallel()
		cfg := htmltomarkdown.DefaultConfiguration()
		cfg.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)
		cfg.SetMaxInputBytes(256 * 1024)

		env := htmltomarkdown.CreateDefaultEnvironment(cfg)
		env.AddConverter(htmltomarkdown.TableConverter{})

		converter := htmltomarkdown.NewWithEnvironment(env)
		md, err := converter.Convert("<h1>Oak</h1><table><tr><th>Age</th></tr><tr><td>42</td></tr></table>")
		if err != nil {
			t.Fatal(err)
		}
		want := "# Oak\n\n| Age |\n|---|\n| 42 |"
		if md != want {
			t.Fatalf("got %q, want %q", md, want)
		}
	})

	t.Run("laravel route handler", func(t *testing.T) {
		t.Parallel()
		opts := laravel.Options{
			Packages: []laravel.Package{
				laravelhtmltomarkdown.New(func(cfg *laravelhtmltomarkdown.Config) {
					cfg.Options.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)
					cfg.Options.SetMaxInputBytes(256 * 1024)
					cfg.Tables = true
				}),
			},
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
							return web.Fail(err)
						}
						return web.Text(md)
					})
				},
			},
		}
		app := laraveltest.New(t, opts)
		app.PostJSON("/api/convert", map[string]string{
			"html": "<h1>Oak</h1><table><tr><th>Page</th></tr><tr><td>1</td></tr></table>",
		}).AssertOK().AssertSee("# Oak\n\n| Page |\n|---|\n| 1 |")
	})

	t.Run("concurrent shared converter", func(t *testing.T) {
		t.Parallel()
		converter := htmltomarkdown.NewWithOptions(htmltomarkdown.Options{
			"list_item_style_alternate": "*",
		})
		var wg sync.WaitGroup
		errs := make(chan error, 4)
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				md, err := converter.Convert("<ul><li>A</li></ul>")
				if err != nil {
					errs <- err
				} else if md != "- A" {
					errs <- errors.New("unexpected output: " + md)
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
	})

	t.Run("limits and reuse", func(t *testing.T) {
		t.Parallel()
		converter := htmltomarkdown.New()
		converter.Config().SetMaxInputBytes(16).SetMaxDepth(8)

		_, err := converter.Convert("<p>This input is longer than 16 bytes.</p>")
		var tooLarge *htmltomarkdown.InputTooLargeError
		if !errors.Is(err, htmltomarkdown.ErrInputTooLarge) || !errors.As(err, &tooLarge) || tooLarge.Limit != 16 {
			t.Fatalf("expected InputTooLargeError(16), got %v", err)
		}

		deep := strings.Repeat("<div>", 20) + "x" + strings.Repeat("</div>", 20)
		converter.Config().SetMaxInputBytes(htmltomarkdown.DefaultMaxInputBytes)
		if _, err := converter.Convert(deep); !errors.Is(err, htmltomarkdown.ErrDepthLimit) {
			t.Fatalf("expected ErrDepthLimit, got %v", err)
		}

		ok, err := converter.Convert("<p>Oak</p>")
		if err != nil || ok != "Oak" {
			t.Fatalf("got (%q, %v), want (%q, nil)", ok, err, "Oak")
		}
	})

	t.Run("custom pre-converter and kinded wrapper", func(t *testing.T) {
		t.Parallel()
		converter := htmltomarkdown.New()
		converter.Environment().AddConverter(calloutDivConverter{})

		md, err := converter.Convert(`<div class="callout">Read <strong>this</strong><span data-ignore="1"> hidden</span></div><div><code>x()</code></div>`)
		if err != nil {
			t.Fatal(err)
		}
		want := "> Read **this**\n\n<div><code>x&#40;&#41;</code></div>"
		if md != want {
			t.Fatalf("got %q, want %q", md, want)
		}
	})
}
