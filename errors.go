package htmltomarkdown

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidHTML indicates that non-whitespace input produced no convertible
	// HTML content or lacked a root html element.
	// PHP equivalent: InvalidArgumentException("Invalid HTML was provided").
	//lint:ignore ST1005 Exact message matches PHP league/html-to-markdown parity fixtures.
	ErrInvalidHTML = errors.New("Invalid HTML was provided")

	// ErrCoercion indicates that a configuration option could not be coerced to
	// a string.
	// PHP equivalent: InvalidArgumentException("Cannot coerce this value to string").
	//lint:ignore ST1005 Exact message matches PHP league/html-to-markdown parity fixtures.
	ErrCoercion = errors.New("Cannot coerce this value to string")

	// ErrInputTooLarge indicates that an HTML input exceeded the configured byte
	// limit. Match with errors.Is or inspect limits via [*InputTooLargeError].
	ErrInputTooLarge = errors.New("HTML input exceeds byte limit")

	// ErrDepthLimit indicates that parsed HTML nesting exceeded the configured
	// depth limit. Match with errors.Is or inspect the limit via [*DepthLimitError].
	ErrDepthLimit = errors.New("HTML nesting exceeds depth limit")

	// ErrConverter indicates that a custom converter failed during pre-conversion
	// or conversion. Match with errors.Is or inspect details via [*ConverterError].
	ErrConverter = errors.New("converter error")
)

// InputTooLargeError reports that the input byte length exceeded the configured
// [Configuration.MaxInputBytes] limit.
type InputTooLargeError struct {
	// Limit is the configured maximum number of UTF-8 bytes.
	Limit int
	// Actual is the byte length of the rejected input.
	Actual int
}

// Error implements error.
func (e *InputTooLargeError) Error() string {
	return fmt.Sprintf("HTML input has %d bytes, above the %d-byte limit", e.Actual, e.Limit)
}

// Unwrap allows matching with errors.Is(err, ErrInputTooLarge).
func (e *InputTooLargeError) Unwrap() error {
	return ErrInputTooLarge
}

// DepthLimitError reports that the parsed DOM exceeded the configured
// [Configuration.MaxDepth] nesting limit.
type DepthLimitError struct {
	// Limit is the configured maximum nesting depth below the document root.
	Limit int
}

// Error implements error.
func (e *DepthLimitError) Error() string {
	return fmt.Sprintf("HTML nesting exceeds depth limit %d", e.Limit)
}

// Unwrap allows matching with errors.Is(err, ErrDepthLimit).
func (e *DepthLimitError) Unwrap() error {
	return ErrDepthLimit
}

// ConverterError wraps an error returned by a custom [Converter] or
// [PreConverter].
type ConverterError struct {
	// Message is the human-readable failure message.
	Message string
	// Err is the underlying error returned by the converter, if any.
	Err error
}

// Error implements error.
func (e *ConverterError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return ErrConverter.Error()
}

// Unwrap allows matching against both [ErrConverter] and the underlying error.
func (e *ConverterError) Unwrap() []error {
	if e.Err != nil {
		return []error{ErrConverter, e.Err}
	}
	return []error{ErrConverter}
}
