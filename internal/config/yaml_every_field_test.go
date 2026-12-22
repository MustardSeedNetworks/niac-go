package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// TestSaveKeepsEveryAuthoredField loads documents that between them set every
// field of the scenario model, saves them, and expects the same document back.
//
// The coverage half is what stops the next field from being lost: authored
// faults were loadable for months while every save, import and merge deleted
// them. A field added to the model fails here until a fixture sets it, and then
// fails again until the serializer writes it.
func TestSaveKeepsEveryAuthoredField(t *testing.T) {
	set := make(map[string]bool)
	// Fields a save deliberately writes in another form.
	rewritten := map[string]string{
		"Segment.Config": "the referenced file's devices are written inline",
	}

	for _, name := range []string{"routed.yaml", "segmented.yaml"} {
		t.Run(name, func(t *testing.T) {
			assertSaveKeeps(t, filepath.Join("testdata", "every_field", name), set)
		})
	}

	for _, field := range modelFields(reflect.TypeFor[converter.Config](), make(map[reflect.Type]bool)) {
		if !set[field] && rewritten[field] == "" {
			t.Errorf("no every_field fixture sets %s, so nothing proves a save keeps it", field)
		}
	}
}

// assertSaveKeeps loads and saves one document, expects it unchanged, and
// records the fields it sets.
func assertSaveKeeps(t *testing.T, path string, set map[string]bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var authored converter.Config
	if err = yaml.Unmarshal(data, &authored); err != nil {
		t.Fatal(err)
	}
	collectSetFields(reflect.ValueOf(authored), set)

	want, err := yaml.Marshal(authored)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadYAMLBytes(data)
	if err != nil {
		t.Fatalf("LoadYAMLBytes() error = %v", err)
	}
	got, err := MarshalConfigYAML(cfg)
	if err != nil {
		t.Fatalf("MarshalConfigYAML() error = %v", err)
	}
	if diff := lineDiff(string(want), string(got)); diff != "" {
		t.Errorf("saving changed the document (- authored, + saved):\n%s", diff)
	}
}

// modelFields names every field reachable from a model type as Type.Field.
func modelFields(typ reflect.Type, seen map[reflect.Type]bool) []string {
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Map {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct || seen[typ] {
		return nil
	}
	seen[typ] = true
	var fields []string
	for field := range typ.Fields() {
		fields = append(fields, typ.Name()+"."+field.Name)
		fields = append(fields, modelFields(field.Type, seen)...)
	}
	return fields
}

// collectSetFields records every Type.Field holding a non-zero value.
func collectSetFields(value reflect.Value, set map[string]bool) {
	kind := value.Kind()
	switch {
	case kind == reflect.Pointer && !value.IsNil():
		collectSetFields(value.Elem(), set)
	case kind == reflect.Slice:
		for i := range value.Len() {
			collectSetFields(value.Index(i), set)
		}
	case kind == reflect.Struct:
		for field, fieldValue := range value.Fields() {
			if !fieldValue.IsZero() {
				set[value.Type().Name()+"."+field.Name] = true
				collectSetFields(fieldValue, set)
			}
		}
	}
}

// lineDiff lists the lines only one side has; both sides come from the same
// encoder, so a kept field is the same line in both.
func lineDiff(want, got string) string {
	count := make(map[string]int)
	for line := range strings.SplitSeq(want, "\n") {
		count[line]++
	}
	for line := range strings.SplitSeq(got, "\n") {
		count[line]--
	}
	var diff strings.Builder
	for line := range strings.SplitSeq(want+"\n"+got, "\n") {
		switch n := count[line]; {
		case n > 0:
			diff.WriteString("- " + line + "\n")
		case n < 0:
			diff.WriteString("+ " + line + "\n")
		}
		count[line] = 0
	}
	return diff.String()
}
