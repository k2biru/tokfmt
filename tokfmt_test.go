package tokfmt_test

import (
	"testing"

	"github.com/k2biru/tokfmt"
)

// Priority defines a generic custom integer type satisfying the fmt.Stringer interface.
type Priority int

func (p Priority) String() string {
	switch p {
	case 1:
		return "high"
	case 2:
		return "medium"
	default:
		return "low"
	}
}

// Metadata represents a generic embedded tracking struct.
type Metadata struct {
	ID string `json:"id" yaml:"id_key"`
}

// Payload represents a completely abstract data structure for parsing tests.
type Payload struct {
	Metadata
	Level Priority `json:"level" yaml:"priority_level"`
	Code  int      `json:"code" yaml:"sys_code"`
	Value *float64 `json:"value" yaml:"raw_value"`
}

func TestExpand(t *testing.T) {
	type args struct {
		template string
		data     any // Adjusted to 'any' to robustly test structural edge-cases like raw nils/primitives
		opts     []tokfmt.Option
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "Automatic native parser using String() method",
			args: args{
				template: "/api/v1/status/{id}?res={level}",
				data: &Payload{
					Metadata: Metadata{ID: "6655"},
					Level:    2,
				},
				opts: nil,
			},
			want:    "/api/v1/status/6655?res=medium",
			wantErr: false,
		},
		{
			name: "Alternative metadata tag evaluation via WithTagName",
			args: args{
				template: "/metrics/{id_key}/logs/{sys_code}?state={priority_level}",
				data: &Payload{
					Metadata: Metadata{ID: "ABC77"},
					Level:    1,
					Code:     1012,
				},
				opts: []tokfmt.Option{
					tokfmt.WithTagName("yaml"),
				},
			},
			want:    "/metrics/ABC77/logs/1012?state=high",
			wantErr: false,
		},
		{
			name: "Safe execution with pointer values that evaluate to nil",
			args: args{
				template: "Output value: {value}",
				data: &Payload{
					Value: nil, // Should render an empty string space safely
				},
				opts: nil,
			},
			want:    "Output value: ",
			wantErr: false,
		},
		{
			name: "Escape default delimiters using double brackets",
			args: args{
				template: "Ignore escape: {{id}} but render: {id}",
				data: &Payload{
					Metadata: Metadata{ID: "777"},
				},
				opts: nil,
			},
			want:    "Ignore escape: {id} but render: 777",
			wantErr: false,
		},
		{
			name: "Custom delimiters execution with matching custom escape syntax",
			args: args{
				template: "Bypass: [[id_key]] and process: [id_key]",
				data: &Payload{
					Metadata: Metadata{ID: "888"},
				},
				opts: []tokfmt.Option{
					tokfmt.WithTagName("yaml"),
					tokfmt.WithDelimiters("[", "]"),
				},
			},
			want:    "Bypass: [id_key] and process: 888",
			wantErr: false,
		},
		{
			name: "Failure case due to unmapped placeholder tags left over",
			args: args{
				template: "/api/v1/item/{id}/telemetry/{missing_tag}",
				data: &Payload{
					Metadata: Metadata{ID: "9988"},
				},
				opts: nil,
			},
			want:    "",
			wantErr: true,
		},
		{
			name: "Failure case when explicit naked nil object is provided",
			args: args{
				template: "/api/v1/{id}",
				data:     nil,
				opts:     nil,
			},
			want:    "",
			wantErr: true,
		},
		{
			name: "Failure case when target type passed is a basic string primitive instead of struct",
			args: args{
				template: "/api/v1/{id}",
				data:     "raw-string-payload-not-a-struct",
				opts:     nil,
			},
			want:    "",
			wantErr: true,
		},
		{
			name: "Failure case when a typed struct pointer itself evaluates to nil",
			args: args{
				template: "/api/v1/{id}",
				data:     (*Payload)(nil),
				opts:     nil,
			},
			want:    "",
			wantErr: true,
		},
	}

	// Dynamic test insertion appending a custom closure handler to the layout loop
	customParserTest := struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		name: "Explicit custom parser function option override",
		args: args{
			template: "/api/v1/code/{code}",
			data: &Payload{
				Code: 99,
			},
			opts: []tokfmt.Option{
				tokfmt.WithFormatter(func(v any) (string, bool) {
					if val, ok := v.(int); ok && val == 99 {
						return "custom-parsed-ninety-nine", true
					}
					return "", false
				}),
			},
		},
		want:    "/api/v1/code/custom-parsed-ninety-nine",
		wantErr: false,
	}
	tests = append(tests, customParserTest)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tokfmt.Expand(tt.args.template, tt.args.data, tt.args.opts...)
			if (err != nil) != tt.wantErr {
				t.Errorf("Expand() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("Expand() got = %q, want %q", got, tt.want)
			}
		})
	}
}

// BenchmarkExpandStandard evaluates performance processing a flat embedded struct with native types
func BenchmarkExpandStandard(b *testing.B) {
	val := 123.45
	data := &Payload{
		Metadata: Metadata{ID: "generic-id-string-12345"},
		Level:    1,
		Code:     200,
		Value:    &val,
	}
	template := "/api/v1/resource/{id}/data?code={code}&val={value}"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = tokfmt.Expand(template, data)
	}
}

// BenchmarkExpandWithOptions evaluates the performance overhead of custom option processing loops
func BenchmarkExpandWithOptions(b *testing.B) {
	data := &Payload{
		Metadata: Metadata{ID: "generic-id-string-12345"},
		Level:    2,
		Code:     500,
	}
	template := "/gateway/{id_key}/errors/{sys_code}?status={priority_level}"

	customFormatter := tokfmt.WithFormatter(func(v any) (string, bool) {
		if val, ok := v.(int); ok && val == 500 {
			return "CRITICAL_SYSTEM_ERROR", true
		}
		return "", false
	})
	tagNameOpt := tokfmt.WithTagName("yaml")
	delimOpt := tokfmt.WithDelimiters("{", "}")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = tokfmt.Expand(template, data, customFormatter, tagNameOpt, delimOpt)
	}
}

// CustomType is a generic user-defined type that implements fmt.Stringer.
type CustomType int

func (c CustomType) String() string {
	switch c {
	case 1:
		return "alpha"
	default:
		return "omega"
	}
}

func TestExpandString(t *testing.T) {
	type args struct {
		template string
		data     map[string]any
		opts     []tokfmt.Option
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "Standard map substitution with primitive and custom stringer types",
			args: args{
				template: "item_{key_one}_modifier_{key_two}_type_{key_three}",
				data: map[string]any{
					"key_one":   "abc",
					"key_two":   100,
					"key_three": CustomType(1),
				},
				opts: nil,
			},
			want:    "item_abc_modifier_100_type_alpha",
			wantErr: false,
		},
		{
			name: "Partial substitution leaving unmapped tokens untouched",
			args: args{
				template: "template_{token_a}_isolated_{token_b}",
				data: map[string]any{
					"token_a": "resolved_value",
					// token_b is omitted intentionally to confirm it stays as literal '{token_b}'
				},
				opts: nil,
			},
			want:    "template_resolved_value_isolated_{token_b}",
			wantErr: false,
		},
		{
			name: "Verify map escaping bypass rule preserves syntax blocks",
			args: args{
				template: "static_{{escape_key}}_dynamic_{escape_key}",
				data: map[string]any{
					"escape_key": "passed",
				},
				opts: nil,
			},
			want:    "static_{escape_key}_dynamic_passed",
			wantErr: false,
		},
		{
			name: "Verify custom multi-character delimiters with double escape tracking",
			args: args{
				template: "data:<%key_node%> escape:<%%key_node%%>",
				data: map[string]any{
					"key_node": "active",
				},
				opts: []tokfmt.Option{
					tokfmt.WithDelimiters("<%", "%>"),
				},
			},
			want:    "data:active escape:<%key_node%>",
			wantErr: false,
		},
	}

	// Dynamically append the custom formatter execution path
	customFormatterTest := struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		name: "Execution with an explicit custom formatter closure option",
		args: args{
			template: "base_string_with_{target_node}",
			data: map[string]any{
				"target_node": 99,
			},
			opts: []tokfmt.Option{
				tokfmt.WithFormatter(func(v any) (string, bool) {
					if val, ok := v.(int); ok && val == 99 {
						return "custom_evaluated_99", true
					}
					return "", false
				}),
			},
		},
		want:    "base_string_with_custom_evaluated_99",
		wantErr: false,
	}
	tests = append(tests, customFormatterTest)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tokfmt.ExpandString(tt.args.template, tt.args.data, tt.args.opts...)
			if (err != nil) != tt.wantErr {
				t.Errorf("ExpandString() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ExpandString() got = %q, want %q", got, tt.want)
			}
		})
	}
}

// BenchmarkExpandString measures performance and allocations using generic inputs
func BenchmarkExpandString(b *testing.B) {
	template := "prefix_{key_one}_middle_{key_two}_suffix_{key_three}"
	data := map[string]any{
		"key_one":   "value_string",
		"key_two":   500,
		"key_three": CustomType(1),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = tokfmt.ExpandString(template, data)
	}
}
