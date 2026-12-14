package laravelhtmltomarkdown_test

import (
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
	"github.com/bowerbird-si/laravel-go-html-to-markdown/laravelhtmltomarkdown"
)

func Example() {
	opts := laravel.Options{
		Packages: []laravel.Package{
			laravelhtmltomarkdown.New(func(cfg *laravelhtmltomarkdown.Config) {
				cfg.Options.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)
				cfg.Tables = true
			}),
		},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/markdown", func(r *web.Request) *web.Response {
					var body struct {
						HTML string `json:"html"`
					}
					if err := r.JSONInto(&body); err != nil {
						return web.Fail(err)
					}
					md, err := laravelhtmltomarkdown.Convert(r.Context(), body.HTML)
					if err != nil {
						return web.Fail(err)
					}
					return web.Text(md)
				})
			},
		},
	}
	fmt.Println(len(opts.Packages))
	// Output: 1
}
