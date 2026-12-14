package htmltomarkdown_test

import (
	"fmt"
	"log"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	html := "<h1>Field notes</h1><p>Bring a <strong>pencil</strong>.</p>"
	markdown, err := htmltomarkdown.New().Convert(html)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(markdown)
	// Output:
	// Field notes
	// ===========
	//
	// Bring a **pencil**.
}
