package converter

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
	"github.com/go-playground/validator/v10"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// ruleError is a rule that a value broke, as findingOf reads it.
type ruleError struct {
	validator.FieldError

	tag, param string
	value      any
}

func (r ruleError) Tag() string       { return r.tag }
func (r ruleError) Param() string     { return r.param }
func (r ruleError) Value() any        { return r.value }
func (r ruleError) Namespace() string { return "Config.setting" }

// wrongFinding is why findingOf's words do not fit a rule, or nothing when they do.
// value is what the setting holds.
func wrongFinding(owner reflect.Type, field, tag, param string, value any) string {
	kind := reflect.TypeOf(value).Kind()
	number := kind >= reflect.Int && kind <= reflect.Float64
	switch tag {
	case "gt", "gte", "lte":
		if !number {
			return "is worded for a number"
		}
		if tag == "gt" && param != "0" {
			return "is worded as above zero"
		}
	case "max":
		if number || kind == reflect.Bool || kind == reflect.Struct {
			return "is worded for how much a setting holds"
		}
	case "required_with":
		if owner != reflect.TypeFor[DhcpServer]() && owner != reflect.TypeFor[DhcpScope]() {
			return "is worded for a DHCP pool"
		}
	}
	finding := findingOf(ruleError{tag: tag, param: param, value: value})
	if finding.Text.Code == string(i18n.FoundSettingInvalid) {
		return "has no words"
	}
	said := fmt.Sprint(finding.Reason, finding.Text.Values)
	if redact.Key(field) && strings.Contains(said, plantedValue) {
		return "quotes a credential"
	}
	return ""
}

const plantedValue = "planted-secret"

// wrongFindings lists the rules, on what a document of the given type can hold, that
// findingOf words wrongly.
func wrongFindings(document reflect.Type, seen map[reflect.Type]bool) []string {
	for slices.Contains([]reflect.Kind{reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map}, document.Kind()) {
		document = document.Elem()
	}
	if document.Kind() != reflect.Struct || seen[document] {
		return nil
	}
	seen[document] = true
	var wrong []string
	for field := range document.Fields() {
		wrong = append(wrong, wrongTags(document, field)...)
		wrong = append(wrong, wrongFindings(field.Type, seen)...)
	}
	return wrong
}

func wrongTags(owner reflect.Type, field reflect.StructField) []string {
	var wrong []string
	held := field.Type
	for rule := range strings.SplitSeq(field.Tag.Get("validate"), ",") {
		for held.Kind() == reflect.Pointer {
			held = held.Elem()
		}
		switch rule {
		case "", "omitempty":
			continue
		case "dive":
			held = held.Elem()
			continue
		}
		value := reflect.New(held).Elem()
		if held.Kind() == reflect.String {
			value.SetString(plantedValue)
		}
		tag, param, _ := strings.Cut(rule, "=")
		if why := wrongFinding(owner, field.Name, tag, param, value.Interface()); why != "" {
			wrong = append(wrong, fmt.Sprintf("%s.%s: %q %s", owner.Name(), field.Name, rule, why))
		}
	}
	return wrong
}

func TestEveryRuleOfAConfigIsWordedAsItIsMeant(t *testing.T) {
	seen := map[reflect.Type]bool{}
	for _, wrong := range wrongFindings(reflect.TypeFor[Config](), seen) {
		t.Errorf("%s: give it words of its own in findingOf", wrong)
	}
	for _, holder := range []reflect.Type{
		reflect.TypeFor[DhcpScope](), reflect.TypeFor[CommunityInclude](), reflect.TypeFor[StpConfig](),
	} {
		if !seen[holder] {
			t.Errorf("%s was not reached from Config", holder)
		}
	}

	type planted struct {
		Host     string   `validate:"omitempty,hostname"`
		Count    int      `validate:"gt=5"`
		Speed    *int     `validate:"omitempty,max=3"`
		Name     string   `validate:"gte=2"`
		Address  string   `validate:"required_with=Host"`
		Password string   `validate:"required,oneof=a b"`
		Tokens   []string `validate:"max=2,dive,ip"`
		Fine     []string `validate:"required,max=2,unique,dive,max=8"`
	}
	want := []string{
		`planted.Host: "hostname" has no words`,
		`planted.Count: "gt=5" is worded as above zero`,
		`planted.Speed: "max=3" is worded for how much a setting holds`,
		`planted.Name: "gte=2" is worded for a number`,
		`planted.Address: "required_with=Host" is worded for a DHCP pool`,
		`planted.Password: "oneof=a b" quotes a credential`,
		`planted.Tokens: "ip" quotes a credential`,
	}
	if got := wrongFindings(reflect.TypeFor[planted](), map[reflect.Type]bool{}); !slices.Equal(got, want) {
		t.Errorf("planted rules:\n got %q\nwant %q", got, want)
	}
}

// The checks that no tag can express report a tag of their own.
func TestEveryReportedRuleIsWorded(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	reported := 0
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		parsed, parseErr := parser.ParseFile(token.NewFileSet(), file.Name(), nil, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			if method, ok := call.Fun.(*ast.SelectorExpr); !ok || method.Sel.Name != "ReportError" {
				return true
			}
			reported++
			field, tag := literal(call.Args[2]), literal(call.Args[3])
			if why := wrongFinding(nil, field, tag, "", plantedValue); field == "" || why != "" {
				t.Errorf("%s: ReportError of %q for %q %s", file.Name(), tag, field, why)
			}
			return true
		})
	}
	if reported == 0 {
		t.Error("found no ReportError call")
	}
}

func literal(expression ast.Expr) string {
	basic, ok := expression.(*ast.BasicLit)
	if !ok {
		return ""
	}
	text, _ := strconv.Unquote(basic.Value)
	return text
}
