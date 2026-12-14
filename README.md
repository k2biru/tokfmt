# tokfmt

`tokfmt` is a small Go package for replacing bracketed placeholders in template strings using fields from structs or keys from a map.

It supports standard Go struct tags (`json` by default), custom delimiters, custom field formatters, embedded structs, and escaping syntax.

## Features

- **Struct support (`Expand`)**: Resolves placeholders using struct field tags (`json` by default).
- **Map support (`ExpandString`)**: Resolves placeholders using a `map[string]any`.
- **Strict by default**: Both functions fail on a missing placeholder, unless it is listed in `WithIgnore`.
- **Embedded structs**: Automatically flattens anonymous/embedded struct fields.
- **Custom delimiters**: Supports custom start/end markers like `<%` and `%>` instead of `{` and `}`.
- **Custom type formatters**: Intercept specific data types before fallback formatting applies.
- **Delimiter escaping**: Handles double delimiters (like `{{` and `}}`) as literal character escapes.
- **Stringer integration**: Automatically checks if field types implement `fmt.Stringer` (on value or pointer receivers).

---

## Installation

```bash
go get github.com/k2biru/tokfmt
```

---

## Usage

### 1. Expand using a Struct

By default, `Expand` looks for the `json` tag on struct fields.

```go
package main

import (
	"fmt"
	"log"

	"github.com/k2biru/tokfmt"
)

type User struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

func main() {
	user := User{Name: "Alice", Role: "Admin"}
	
	result, err := tokfmt.Expand("Hello {name}, your role is {role}.", user)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(result)
	// Output: Hello Alice, your role is Admin.
}
```

If the template contains unmapped placeholders after evaluation, `Expand` returns an error detailing the leftover placeholder.

---

### 2. Expand using a Map

Use `ExpandString` when working with dynamic maps. Like `Expand`, it returns an error if a placeholder is missing from the map. Use `WithIgnore` to leave selected placeholders intact.

```go
data := map[string]any{
	"host": "localhost",
	"port": 8080,
}

tpl := "Connecting to {host}:{port} (timeout: {timeout}s)..."

result, err := tokfmt.ExpandString(tpl, data, tokfmt.WithIgnore("timeout"))
if err != nil {
	log.Fatal(err)
}

fmt.Println(result)
// Output: Connecting to localhost:8080 (timeout: {timeout}s)...
```

---

## Configuration Options

Both `Expand` and `ExpandString` accept functional options to customize parsing behavior.

### Allow Missing Placeholders (`WithIgnore`)

List the names, without delimiters, that may have no value:

```go
result, _ := tokfmt.ExpandString("{host} {timeout}", map[string]any{"host": "localhost"},
	tokfmt.WithIgnore("timeout"))
// Output: localhost {timeout}
```

An ignored placeholder that does have a value is replaced as usual. Inserted values are never expanded again.

### Extra Values from a Map (`WithMap`)

Fill placeholders that the struct does not define:

```go
user := User{Name: "Alice", Role: "Admin"}
extra := map[string]any{"env": "prod", "name": "ignored"}

result, _ := tokfmt.Expand("{name} ({role}) on {env}", user, tokfmt.WithMap(extra))
// Output: Alice (Admin) on prod
```

The struct takes priority: a tagged field wins over a map key of the same name, even if the field is empty. `Expand` still returns an error if a placeholder is found in neither source. With `ExpandString`, the `data` argument takes priority and `WithMap` supplies defaults, so one option can be shared across many calls.

---

### Custom Delimiters (`WithDelimiters`)

Change the opening and closing markers:

```go
tpl := "Hello <%name%>, welcome back!"
user := User{Name: "Bob"}

result, _ := tokfmt.Expand(tpl, user, tokfmt.WithDelimiters("<%", "%>"))
// Output: Hello Bob, welcome back!
```

### Custom Tag Name (`WithTagName`)

Specify a struct tag other than `json` (e.g., `db`, `yaml`, or a custom tag):

```go
type Config struct {
	DBHost string `yaml:"db_host"`
}

cfg := Config{DBHost: "127.0.0.1"}

result, _ := tokfmt.Expand("Host: {db_host}", cfg, tokfmt.WithTagName("yaml"))
// Output: Host: 127.0.0.1
```

### Custom Formatters (`WithFormatter`)

Register custom functions to format specific data types (such as custom structs, money amounts, or timestamps) before `tokfmt` falls back to `fmt.Stringer` or standard `fmt.Sprintf("%v", ...)` rules.

```go
type CentAmount int

// Custom formatter converts cents to a formatted currency string.
currencyFormatter := func(v any) (string, bool) {
	if cents, ok := v.(CentAmount); ok {
		return fmt.Sprintf("$%.2f", float64(cents)/100.0), true
	}
	return "", false
}

type Item struct {
	Price CentAmount `json:"price"`
}

item := Item{Price: 1999}

result, _ := tokfmt.Expand("Total: {price}", item, tokfmt.WithFormatter(currencyFormatter))
// Output: Total: $19.99
```

---

## Escaping Delimiters

To write literal delimiter characters in your template, double the delimiter:

- `{` and `}` become `{{` and `}}`
- `<%` and `%>` become `<%%` and `%%>`

```go
user := User{Name: "Alice"}
tpl := "Hello {name}! To use a template variable, write {{variable_name}}."

result, _ := tokfmt.Expand(tpl, user)
// Output: Hello Alice! To use a template variable, write {variable_name}.
```

---

## Struct Embedding

`tokfmt` automatically traverses anonymous embedded struct fields to collect tags:

```go
type AuditHeader struct {
	CreatedBy string `json:"created_by"`
}

type Order struct {
	AuditHeader
	OrderID string `json:"order_id"`
}

order := Order{
	AuditHeader: AuditHeader{CreatedBy: "admin"},
	OrderID:     "ORD-102",
}

result, _ := tokfmt.Expand("Order {order_id} created by {created_by}", order)
// Output: Order ORD-102 created by admin
```

---

## Error Handling

`Expand` can return the following errors (`ExpandString` returns only the last one):

- `tokfmt.ErrNilObject`: Triggered when `obj` is `nil`.
- `tokfmt.ErrInvalidType`: Triggered when `obj` is not a struct or a non-nil pointer resolving to a struct.
- Standard `fmt.Errorf`: Returned if the template has `{placeholders}` with no value that are not listed in `WithIgnore`. The message lists them.

---

## License

[MIT](LICENSE.md)