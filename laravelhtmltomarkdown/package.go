package laravelhtmltomarkdown

import (
	"context"
	"errors"
	"fmt"
	"slices"

	laravel "go.laravel.com"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
)

// Package installs the shared [*htmltomarkdown.HtmlConverter] service into a
// Laravel for Go application. Its zero value installs League-compatible
// defaults. Register builds fresh immutable state per application, so one
// Package value can be shared across parallel tests.
type Package struct {
	configure []func(cfg *Config)
}

// New returns a [*Package]. Each configure callback runs after
// HTML_TO_MARKDOWN_* environment variables have been read:
//
//	laravel.Options{
//		Packages: []laravel.Package{
//			laravelhtmltomarkdown.New(func(cfg *laravelhtmltomarkdown.Config) {
//				cfg.Options.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)
//				cfg.Tables = true
//			}),
//		},
//	}
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register installs the validated HTML-to-Markdown service into app. Returns an
// error on invalid environment variables or configuration, stopping the
// application from starting.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return errors.New("laravelhtmltomarkdown: package is nil; construct it with New")
	}

	cfg := DefaultConfig()
	if err := cfg.readFrom(app.Env()); err != nil {
		return fmt.Errorf("laravelhtmltomarkdown: %w", err)
	}
	if err := app.Env().Err(); err != nil {
		return fmt.Errorf("laravelhtmltomarkdown: %w", err)
	}
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("laravelhtmltomarkdown: %w", err)
	}

	cloned := cfg.Clone()
	svc := &service{
		converter: cloned.Converter(),
		config:    cloned,
	}
	app.Services(svc)
	return nil
}

type service struct {
	converter *htmltomarkdown.HtmlConverter
	config    Config
}

func serviceFrom(ctx context.Context) *service {
	return laravel.ServicesOf[*service](ctx)
}

// From returns the application's registered shared [*htmltomarkdown.HtmlConverter].
//
// Like [laravel.ServicesOf], From panics when ctx carries no application that
// registered [Package].
func From(ctx context.Context) *htmltomarkdown.HtmlConverter {
	return serviceFrom(ctx).converter
}

// ConfigFrom returns a cloned copy of the application's validated [Config].
func ConfigFrom(ctx context.Context) Config {
	return serviceFrom(ctx).config.Clone()
}

// Convert converts html using the application's registered
// [*htmltomarkdown.HtmlConverter].
func Convert(ctx context.Context, html string) (string, error) {
	return From(ctx).Convert(html)
}
