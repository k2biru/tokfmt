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
	data       map[string]any
	ignored    map[string]bool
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

// WithMap supplies extra token values from a map. The primary source (the struct
// in Expand, or the data argument in ExpandString) takes priority; the map is only
// consulted for keys the primary source does not define.
// When used more than once, later maps override earlier ones for the same key.
func WithMap(data map[string]any) Option {
	return func(c *config) {
		if c.data == nil {
			c.data = make(map[string]any, len(data))
		}
		for key, val := range data {
			c.data[key] = val
		}
	}
}

// WithIgnore names placeholders that are allowed to have no value. Pass the names
// without delimiters. An ignored placeholder with no value is left in the output
// as is; one that has a value is replaced as usual.
func WithIgnore(names ...string) Option {
	return func(c *config) {
		if c.ignored == nil {
			c.ignored = make(map[string]bool, len(names))
		}
		for _, name := range names {
			c.ignored[name] = true
		}
	}
}

// Expand substitutes bracketed placeholders within a template string using
// field values gathered from a provided struct object. Placeholders with no matching
// struct field are resolved from the map given by WithMap, if any. It returns an
// error if a placeholder has no value and is not listed in WithIgnore.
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
	addFallback(tags, cfg)

	return renderTemplate(template, tags, cfg)
}

// ExpandString replaces placeholders using a manual map of token keys to values.
// Like Expand, it returns an error if a placeholder has no value and is not listed in WithIgnore.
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
	addFallback(tags, cfg)

	return renderTemplate(template, tags, cfg)
}

// addFallback fills in the WithMap values for keys that are not already defined.
func addFallback(tags map[string]string, cfg *config) {
	for key, val := range cfg.data {
		if _, ok := tags[key]; !ok {
			tags[key] = formatValue(reflect.ValueOf(val), cfg)
		}
	}
}

// renderTemplate coordinates the token identification, escaping logic, and value substitution.
// The template is read once, so inserted values are never expanded again.
func renderTemplate(template string, tags map[string]string, cfg *config) (string, error) {
	if cfg.startDelim == "" || cfg.endDelim == "" {
		return template, nil
	}

	// Dynamically calculate adjacent boundary escape sequences (e.g., '{' -> '{{', '<%' -> '<%%')
	startEsc := cfg.startDelim + string(cfg.startDelim[len(cfg.startDelim)-1])
	endEsc := string(cfg.endDelim[0]) + cfg.endDelim

	// Internal unique control markers used to isolate escaped boundaries during rendering
	markerStart := "\x00TOKSTART\x00"
	markerEnd := "\x00TOKEND\x00"

	// Temporarily mask out authentic escaped sequences
	rest := strings.ReplaceAll(template, startEsc, markerStart)
	rest = strings.ReplaceAll(rest, endEsc, markerEnd)

	unmask := strings.NewReplacer(markerStart, cfg.startDelim, markerEnd, cfg.endDelim)

	var out strings.Builder
	var missing []string

	for {
		start := strings.Index(rest, cfg.startDelim)
		if start < 0 {
			break
		}
		nameStart := start + len(cfg.startDelim)
		length := strings.Index(rest[nameStart:], cfg.endDelim)
		if length < 0 {
			break
		}
		nameEnd := nameStart + length

		// Use the innermost opening delimiter; earlier ones are literal text.
		if inner := strings.LastIndex(rest[nameStart:nameEnd], cfg.startDelim); inner >= 0 {
			start = nameStart + inner
			nameStart = start + len(cfg.startDelim)
		}

		name := rest[nameStart:nameEnd]
		end := nameEnd + len(cfg.endDelim)

		out.WriteString(unmask.Replace(rest[:start]))
		if value, ok := tags[name]; ok {
			out.WriteString(value)
		} else {
			placeholder := rest[start:end]
			out.WriteString(placeholder)
			if !cfg.ignored[name] {
				missing = append(missing, placeholder)
			}
		}
		rest = rest[end:]
	}

	if len(missing) > 0 {
		return "", fmt.Errorf("template contains unmapped placeholders: %s", strings.Join(missing, ", "))
	}

	out.WriteString(unmask.Replace(rest))
	return out.String(), nil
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
