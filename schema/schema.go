// Package schema holds the JSON Schema of the report of factory-lens and checks a document against it.
//
// The module has no dependency outside the standard library, so the check knows only the keywords that
// report.schema.json uses, with the meaning of draft 2020-12, and refuses a schema that uses any other: a
// constraint is never ignored in silence. "format": "date-time" is checked too, which the draft leaves optional.
package schema

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed report.schema.json
var report []byte

// Draft is the only value of "$schema" that is accepted.
const Draft = "https://json-schema.org/draft/2020-12/schema"

// Validate returns nil when the document is a report of the shape of report.schema.json.
func Validate(document []byte) error {
	return validate(report, document)
}

func validate(schemaDocument, document []byte) error {
	compiled, err := compile(schemaDocument)
	if err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	value, err := decode(document)
	if err != nil {
		return fmt.Errorf("document: %w", err)
	}
	return compiled.check(compiled.root, value, "$")
}

// decode reads exactly one JSON value and keeps numbers as they are written.
func decode(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the JSON value")
	}
	return value, nil
}

type compiled struct {
	root     map[string]any
	defs     map[string]any
	patterns map[string]*regexp.Regexp
}

var typeNames = []string{"object", "array", "string", "number", "integer", "boolean"}

// compile reads a schema and fails on anything the check below does not handle.
func compile(data []byte) (*compiled, error) {
	value, err := decode(data)
	if err != nil {
		return nil, err
	}
	root, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("not an object")
	}
	if root["$schema"] != Draft {
		return nil, fmt.Errorf("$schema is not %s", Draft)
	}
	c := &compiled{root: root, patterns: map[string]*regexp.Regexp{}}
	if defs, present := root["$defs"]; present {
		if c.defs, ok = defs.(map[string]any); !ok {
			return nil, errors.New("$defs is not an object")
		}
	}
	if err := c.lint(root, "#"); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *compiled) lint(node any, path string) error {
	schema, ok := node.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: a schema has to be an object", path)
	}
	for keyword, argument := range schema {
		at := path + "/" + keyword
		var good bool
		switch keyword {
		case "title", "description":
			_, good = argument.(string)
		case "$schema":
			good = path == "#"
		case "const":
			good = argument != nil
		case "$ref":
			name, isString := argument.(string)
			name, local := strings.CutPrefix(name, "#/$defs/")
			_, good = c.defs[name]
			good = good && isString && local
		case "type":
			name, isString := argument.(string)
			good = isString && slices.Contains(typeNames, name)
		case "enum":
			values, isList := argument.([]any)
			good = isList && len(values) > 0 && !slices.Contains(values, nil)
		case "format":
			good = argument == "date-time"
		case "pattern":
			source, isString := argument.(string)
			if isString {
				pattern, err := regexp.Compile(source)
				if err != nil {
					return fmt.Errorf("%s: %w", at, err)
				}
				c.patterns[source], good = pattern, true
			}
		case "minLength", "minItems", "minimum", "maximum":
			number, isNumber := argument.(json.Number)
			_, err := number.Float64()
			good = isNumber && err == nil
		case "additionalProperties":
			good = argument == false
		case "required":
			good = isList(argument, func(item any) bool {
				name, isString := item.(string)
				properties, isObject := schema["properties"].(map[string]any)
				_, declared := properties[name]
				return isString && isObject && declared
			})
		case "items":
			if err := c.lint(argument, at); err != nil {
				return err
			}
			good = true
		case "properties", "$defs":
			members, isObject := argument.(map[string]any)
			for name, member := range members {
				if err := c.lint(member, at+"/"+name); err != nil {
					return err
				}
			}
			good = isObject && (keyword == "properties" || path == "#")
		case "oneOf":
			branches, isArray := argument.([]any)
			for i, branch := range branches {
				if err := c.lint(branch, fmt.Sprintf("%s/%d", at, i)); err != nil {
					return err
				}
			}
			good = isArray && len(branches) > 0
		default:
			return fmt.Errorf("%s: keyword not supported by this check", at)
		}
		if !good {
			return fmt.Errorf("%s: value not supported by this check", at)
		}
	}
	return nil
}

func isList(value any, valid func(any) bool) bool {
	items, ok := value.([]any)
	if !ok {
		return false
	}
	for _, item := range items {
		if !valid(item) {
			return false
		}
	}
	return true
}

// check applies every keyword of a schema that compile accepted to a value.
func (c *compiled) check(node any, value any, path string) error {
	schema := node.(map[string]any)
	fail := func(format string, arguments ...any) error {
		return fmt.Errorf("%s: "+format, append([]any{path}, arguments...)...)
	}
	if ref, present := schema["$ref"]; present {
		if err := c.check(c.defs[strings.TrimPrefix(ref.(string), "#/$defs/")], value, path); err != nil {
			return err
		}
	}
	if name, present := schema["type"]; present && !hasType(value, name.(string)) {
		return fail("not of type %s", name)
	}
	if want, present := schema["const"]; present && !equal(want, value) {
		return fail("not the constant %v", want)
	}
	if values, present := schema["enum"]; present {
		if !slices.ContainsFunc(values.([]any), func(want any) bool { return equal(want, value) }) {
			return fail("not one of the allowed values")
		}
	}
	if branches, present := schema["oneOf"]; present {
		matched := 0
		var reasons []string
		for _, branch := range branches.([]any) {
			if err := c.check(branch, value, path); err != nil {
				reasons = append(reasons, err.Error())
			} else {
				matched++
			}
		}
		if matched != 1 {
			return fail("matches %d of the oneOf schemas, not 1 [%s]", matched, strings.Join(reasons, "; "))
		}
	}
	switch typed := value.(type) {
	case string:
		if least, present := schema["minLength"]; present && float64(utf8.RuneCountInString(typed)) < float(least) {
			return fail("shorter than %s", least)
		}
		if source, present := schema["pattern"]; present && !c.patterns[source.(string)].MatchString(typed) {
			return fail("does not match the pattern")
		}
		if _, present := schema["format"]; present {
			if _, err := time.Parse(time.RFC3339, typed); err != nil {
				return fail("not a date-time: %v", err)
			}
		}
	case json.Number:
		if least, present := schema["minimum"]; present && float(typed) < float(least) {
			return fail("less than %s", least)
		}
		if most, present := schema["maximum"]; present && float(typed) > float(most) {
			return fail("greater than %s", most)
		}
	case []any:
		if least, present := schema["minItems"]; present && float64(len(typed)) < float(least) {
			return fail("fewer than %s items", least)
		}
		if items, present := schema["items"]; present {
			for i, item := range typed {
				if err := c.check(items, item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		}
	case map[string]any:
		if required, present := schema["required"]; present {
			for _, name := range required.([]any) {
				if _, has := typed[name.(string)]; !has {
					return fail("required member %q is absent", name)
				}
			}
		}
		properties, _ := schema["properties"].(map[string]any)
		names := make([]string, 0, len(typed))
		for name := range typed {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			member, declared := properties[name]
			if !declared {
				if _, closed := schema["additionalProperties"]; closed {
					return fail("member %q is not allowed", name)
				}
				continue
			}
			if err := c.check(member, typed[name], path+"."+name); err != nil {
				return err
			}
		}
	}
	return nil
}

// float converts a number of the schema or the document. A number too large for a float64 becomes infinite, which
// still compares the right way against a limit.
func float(value any) float64 {
	number, err := value.(json.Number).Float64()
	if err != nil && !math.IsInf(number, 0) {
		return math.NaN()
	}
	return number
}

func hasType(value any, name string) bool {
	switch typed := value.(type) {
	case map[string]any:
		return name == "object"
	case []any:
		return name == "array"
	case string:
		return name == "string"
	case bool:
		return name == "boolean"
	case json.Number:
		if name == "integer" {
			number := float(typed)
			return !math.IsInf(number, 0) && number == math.Trunc(number)
		}
		return name == "number"
	}
	return false
}

func equal(a, b any) bool {
	left, leftNumber := a.(json.Number)
	right, rightNumber := b.(json.Number)
	if leftNumber || rightNumber {
		return leftNumber && rightNumber && float(left) == float(right)
	}
	return reflect.DeepEqual(a, b)
}
