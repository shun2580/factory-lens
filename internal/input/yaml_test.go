package input

import (
	"reflect"
	"strings"
	"testing"
)

func TestYAMLSubsetIsRead(t *testing.T) {
	cases := []struct {
		name, text string
		want       any
	}{
		{"mapping and sequence of mappings", "a: 1\nb:\n  - x: p\n    y: q\n  - x: r\n", map[string]any{"a": "1", "b": []any{map[string]any{"x": "p", "y": "q"}, map[string]any{"x": "r"}}}},
		{"sequence at the indent of its key", "list:\n- one\n- two\nnext: z\n", map[string]any{"list": []any{"one", "two"}, "next": "z"}},
		{"quotes and escapes", "a: \"x: \\\"y\\\"\\n\"\nb: 'it''s # not a comment'\n", map[string]any{"a": "x: \"y\"\n", "b": "it's # not a comment"}},
		{"comments", "# first\na: b # after\nc: \"d # kept\"\n\n", map[string]any{"a": "b", "c": "d # kept"}},
		{"flow sequence", "a: [x, \"y, z\", 'w']\nb: []\n", map[string]any{"a": []any{"x", "y, z", "w"}, "b": []any{}}},
		{"empty value", "a:\nb: c\n", map[string]any{"a": "", "b": "c"}},
		{"scalars stay text", "a: 1\nb: true\nc: 2026-01-01T00:00:00Z\nd: null\n", map[string]any{"a": "1", "b": "true", "c": "2026-01-01T00:00:00Z", "d": "null"}},
		{"nested mapping", "a:\n  b:\n    c: d\n  e: f\n", map[string]any{"a": map[string]any{"b": map[string]any{"c": "d"}, "e": "f"}}},
		{"scalar items", "- a\n- \"b: c\"\n", []any{"a", "b: c"}},
		{"windows line ends", "a: b\r\nc: d\r\n", map[string]any{"a": "b", "c": "d"}},
		{"byte order mark", "\xef\xbb\xbfa: b\n", map[string]any{"a": "b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseYAML([]byte(c.text))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("read %#v, want %#v", got, c.want)
			}
		})
	}
}

func TestYAMLThatIsNotInTheSubsetIsRefused(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"empty", "", "the file is empty"},
		{"only comments", "# a\n\n", "the file is empty"},
		{"not UTF-8", "a: \xff\n", "not UTF-8"},
		{"tab", "a:\n\tb: c\n", "line 2: a tab is not allowed in the indentation"},
		{"two documents", "a: b\n---\nc: d\n", "line 2: only one document, without markers, is read"},
		{"alias", "a: *b\n", `line 1: "*" starts a form of YAML that is not read`},
		{"tag", "a: !x b\n", `line 1: "!" starts a form of YAML that is not read`},
		{"block scalar", "a: |\n  text\n", `line 1: "|" starts a form of YAML that is not read`},
		{"flow mapping", "a: {b: c}\n", `line 1: "{" starts a form of YAML that is not read`},
		{"key twice", "a: b\na: c\n", `line 2: the key "a" is given twice`},
		{"key that is quoted", "\"a\": b\n", `line 1: expected "key: value"`},
		{"key with a space", "a b: c\n", `line 1: the key "a b" is not read (letters, digits, _ - . only)`},
		{"line that is no key", "a: b\nc\n", `line 2: expected "key: value"`},
		{"indent that jumps", "a: b\n  c: d\n", "line 2: unexpected indentation"},
		{"plain colon", "a: b: c\n", `line 1: a plain value holds ": "; put it in quotes`},
		{"quote not closed", "a: \"b\n", "line 1: the quote is not closed"},
		{"text after the quote", "a: \"b\" c\n", "line 1: text after the closing quote"},
		{"unknown escape", "a: \"\\q\"\n", `line 1: the escape \q is not read`},
		{"flow sequence not closed", "a: [b, c\n", "line 1: the flow sequence is not closed on its line"},
		{"flow sequence in a flow sequence", "a: [[b]]\n", "line 1: a flow sequence inside a flow sequence is not read"},
		{"sequence in a sequence", "- - a\n", "line 1: a sequence inside a sequence item on one line is not read"},
		{"empty item of a flow sequence", "a: [b, , c]\n", "line 1: an empty item in the flow sequence"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseYAML([]byte(c.text))
			if err == nil {
				t.Fatalf("read %#v", got)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("refused with %q, want %q", err, c.want)
			}
		})
	}
}
