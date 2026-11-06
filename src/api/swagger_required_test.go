package api

import (
	"encoding/json"
	"os"
	"path"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/f1bonacc1/process-compose/src/types"
)

// responseOnlyTypes are the schemas that appear only in API responses. Every
// field they serialize without `omitempty` is always present on the wire, so
// the OpenAPI spec must list it as required. Request and config schemas are
// left out on purpose: their non-omitempty fields are still optional to send.
var responseOnlyTypes = []any{
	ErrorResponse{},
	LogsResponse{},
	NameResponse{},
	ProjectNameResponse{},
	StatusResponse{},
	types.DependencyGraph{},
	types.DependencyNode{},
	types.MemoryState{},
	types.ProcessPorts{},
	types.ProcessState{},
	types.ProcessesState{},
	types.ProjectState{},
}

// neverNullTypes marshal to a non-null JSON value even when nil.
var neverNullTypes = []reflect.Type{
	reflect.TypeFor[types.Namespaces](), // MarshalJSON defaults nil to [default]
}

type openAPISchema struct {
	Required   []string `json:"required"`
	Properties map[string]struct {
		Nullable bool `json:"nullable"`
	} `json:"properties"`
}

// TestSwaggerRequiredFields keeps the generated spec in step with the Go
// response types: required fields need a `validate:"required"` tag, and
// required fields that can marshal to null also need `extensions:"x-nullable"`.
// Fix failures by adjusting those tags and running `make swag`.
func TestSwaggerRequiredFields(t *testing.T) {
	raw, err := os.ReadFile("../docs/swagger.json")
	if err != nil {
		t.Fatalf("read spec: %v", err)
	}
	var spec struct {
		Components struct {
			Schemas map[string]openAPISchema `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("parse spec: %v", err)
	}

	for _, v := range responseOnlyTypes {
		typ := reflect.TypeOf(v)
		name := path.Base(typ.PkgPath()) + "." + typ.Name()
		t.Run(name, func(t *testing.T) {
			schema, ok := spec.Components.Schemas[name]
			if !ok {
				t.Fatalf("schema %s missing from spec", name)
			}
			wantRequired, wantNullable := expectedFieldRules(typ)

			gotRequired := slices.Clone(schema.Required)
			sort.Strings(gotRequired)
			if !slices.Equal(gotRequired, wantRequired) {
				t.Errorf("required = %v, want %v", gotRequired, wantRequired)
			}
			for _, field := range wantNullable {
				if !schema.Properties[field].Nullable {
					t.Errorf("property %q can be null but is not marked nullable", field)
				}
			}
		})
	}
}

// expectedFieldRules returns the sorted JSON names of the fields that are
// always serialized, and the subset of those that can serialize as null.
func expectedFieldRules(typ reflect.Type) (required, nullable []string) {
	for field := range typ.Fields() {
		if !field.IsExported() {
			continue
		}
		tag, hasTag := field.Tag.Lookup("json")
		jsonName, opts, _ := strings.Cut(tag, ",")
		if jsonName == "-" && opts == "" {
			continue
		}
		if !hasTag || jsonName == "" {
			jsonName = field.Name
		}
		if slices.Contains(strings.Split(opts, ","), "omitempty") {
			continue
		}
		required = append(required, jsonName)
		if canBeNull(field.Type) {
			nullable = append(nullable, jsonName)
		}
	}
	sort.Strings(required)
	return required, nullable
}

func canBeNull(typ reflect.Type) bool {
	if slices.Contains(neverNullTypes, typ) {
		return false
	}
	switch typ.Kind() {
	case reflect.Slice, reflect.Map, reflect.Pointer, reflect.Interface:
		return true
	default:
		return false
	}
}
