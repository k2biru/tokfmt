package tokfmt

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

var (
	// ErrNilObject is returned when the passed data source object evaluates to a literal naked nil.
	ErrNilObject = errors.New("provided object is nil")

	// ErrInvalidType is returned when the data source object is not a struct or a pointer resolving to a struct.
	ErrInvalidType = errors.New("expected a struct or a pointer to a struct")
)

// Formatter defines a closure signature for evaluating custom data types.
type Formatter func(any) (string, bool)

type config struct {
	formatters []Formatter
	tagName    string
	startDelim string
	endDelim   string
}

// Option modifies the parsing and resolution configurations of tokfmt engine execution.
type Option func(*config)

// WithFormatter registers an explicit parser callback to intercept and safely handle
// complex data types or structures before fallback defaults execute.
func WithFormatter(f Formatter) Option {
	return func(c *config) {
		c.formatters = append(c.formatters, f)
	}
}

// WithTagName switches the struct tag target from the default "json" identifier.
func WithTagName(name string) Option {
	return func(c *config) {
		if strings.TrimSpace(name) != "" {
			c.tagName = name
		}
	}
}

// WithDelimiters configures custom character sequences to mark the boundaries of a token.
// If either parameter is empty, it will fall back to the default fields "{" and "}".
func WithDelimiters(start, end string) Option {
	return func(c *config) {
		if start != "" && end != "" {
			c.startDelim = start
			c.endDelim = end
		}
	}
}

// Expand substitutes bracketed placeholders within a template string using
// field values gathered from a provided struct object.
func Expand(template string, obj any, opts ...Option) (string, error) {
	if obj == nil {
		return "", ErrNilObject
	}

	cfg := &config{
		tagName:    "json",
		startDelim: "{",
		endDelim:   "}",
	}
	for _, opt := range opts {
		opt(cfg)
	}

	val := reflect.ValueOf(obj)
	for val.Kind() == reflect.Pointer {
		if val.IsNil() {
			return "", fmt.Errorf("%w: pointer resolves to nil", ErrInvalidType)
		}
		val = val.Elem()
	}

	if val.Kind() != reflect.Struct {
		return "", fmt.Errorf("%w: evaluated type is %s", ErrInvalidType, val.Kind())
	}

	tags := make(map[string]string)
	flattenStruct(val, tags, cfg)

	return renderTemplate(template, tags, cfg, true)
}

// ExpandString replaces placeholders using a manual map of token keys to values.
// It only replaces placeholders where a matching key is found in the map, leaving others intact.
func ExpandString(template string, data map[string]any, opts ...Option) (string, error) {
	cfg := &config{
		startDelim: "{",
		endDelim:   "}",
	}
	for _, opt := range opts {
		opt(cfg)
	}

	tags := make(map[string]string)
	for key, val := range data {
		tags[key] = formatValue(reflect.ValueOf(val), cfg)
	}

	return renderTemplate(template, tags, cfg, false)
}

// renderTemplate coordinates the token identification, escaping logic, and value substitution.
func renderTemplate(template string, tags map[string]string, cfg *config, validate bool) (string, error) {
	if cfg.startDelim == "" || cfg.endDelim == "" {
		return template, nil
	}

	// Dynamically calculate adjacent boundary escape sequences (e.g., '{' -> '{{', '<%' -> '<%%')
	startEsc := cfg.startDelim + string(cfg.startDelim[len(cfg.startDelim)-1])
	endEsc := string(cfg.endDelim[0]) + cfg.endDelim

	// Internal unique control markers used to isolate escaped boundaries during rendering
	markerStart := "\x00TOKSTART\x00"
	markerEnd := "\x00TOKEND\x00"

	result := template

	// Step 1: Temporarily mask out authentic escaped sequences
	result = strings.ReplaceAll(result, startEsc, markerStart)
	result = strings.ReplaceAll(result, endEsc, markerEnd)

	// Step 2: Swap layout identifiers with gathered data strings
	for tag, value := range tags {
		placeholder := cfg.startDelim + tag + cfg.endDelim
		result = strings.ReplaceAll(result, placeholder, value)
	}

	// Step 3: Perform strict structural validation check if requested
	if validate {
		if strings.Contains(result, cfg.startDelim) && strings.Contains(result, cfg.endDelim) {
			return "", fmt.Errorf("template contains unmapped placeholders: %s", result)
		}
	}

	// Step 4: Downgrade masked layout entities back to pure literal string markers
	result = strings.ReplaceAll(result, markerStart, cfg.startDelim)
	result = strings.ReplaceAll(result, markerEnd, cfg.endDelim)

	return result, nil
}

func formatValue(fieldVal reflect.Value, cfg *config) string {
	for fieldVal.Kind() == reflect.Pointer {
		if fieldVal.IsNil() {
			return ""
		}
		fieldVal = fieldVal.Elem()
	}

	if !fieldVal.IsValid() {
		return ""
	}

	item := fieldVal.Interface()

	for _, formatter := range cfg.formatters {
		if s, ok := formatter(item); ok {
			return s
		}
	}

	if stringer, ok := item.(fmt.Stringer); ok {
		return stringer.String()
	}
	if fieldVal.CanAddr() {
		if stringer, ok := fieldVal.Addr().Interface().(fmt.Stringer); ok {
			return stringer.String()
		}
	}

	return fmt.Sprintf("%v", item)
}

func flattenStruct(val reflect.Value, tags map[string]string, cfg *config) {
	if val.Kind() != reflect.Struct {
		return
	}

	typ := val.Type()
	for i := 0; i < val.NumField(); i++ {
		fieldVal := val.Field(i)
		fieldType := typ.Field(i)

		if fieldType.Anonymous {
			flattenStruct(fieldVal, tags, cfg)
			continue
		}

		tag := fieldType.Tag.Get(cfg.tagName)
		if idx := strings.Index(tag, ","); idx != -1 {
			tag = tag[:idx]
		}

		if tag == "" || tag == "-" {
			continue
		}

		if fieldVal.Kind() == reflect.Pointer && fieldVal.IsNil() {
			tags[tag] = ""
		} else {
			tags[tag] = strings.TrimSpace(formatValue(fieldVal, cfg))
		}
	}
}
