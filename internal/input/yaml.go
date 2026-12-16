package input

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// parseYAML reads the part of YAML that the ledger, the escalation records and the improvement records use, because
// the module has no dependency outside the standard library. The subset is:
//
//   - one document, with no "---" line;
//   - block mappings and block sequences, indented with spaces (a sequence may sit at the indent of its key);
//   - keys of letters, digits, "_", "-" and "." that are not quoted;
//   - scalars that are plain, "double quoted" or 'single quoted', and flow sequences of such scalars, "[a, b]";
//   - comments that start with "#" at the start of a line or after a space.
//
// Everything else is refused with the number of the line, so that no part of a file is read in a way that its author
// did not mean: anchors, aliases, tags, block scalars, flow mappings, tabs for indentation, duplicate keys and a plain
// scalar that holds ": ". Every scalar is a string ("1", "true" and "2026-01-01T00:00:00Z" are not typed), a mapping is
// a map[string]any and a sequence is a []any.
func parseYAML(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("not UTF-8")
	}
	text := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	var lines []yamlLine
	for index, raw := range strings.Split(text, "\n") {
		raw = strings.TrimRight(raw, "\r")
		number := index + 1
		content := strings.TrimRight(cutComment(raw), " ")
		if strings.TrimSpace(content) == "" {
			continue
		}
		indent := len(content) - len(strings.TrimLeft(content, " "))
		if strings.HasPrefix(content[indent:], "\t") {
			return nil, fmt.Errorf("line %d: a tab is not allowed in the indentation", number)
		}
		body := content[indent:]
		if body == "---" || body == "..." || strings.HasPrefix(body, "--- ") {
			return nil, fmt.Errorf("line %d: only one document, without markers, is read", number)
		}
		lines = append(lines, yamlLine{number: number, indent: indent, text: body})
	}
	if len(lines) == 0 {
		return nil, errors.New("the file is empty")
	}
	p := &yamlParser{lines: lines}
	value, err := p.block(lines[0].indent)
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.lines) {
		return nil, fmt.Errorf("line %d: unexpected indentation", p.lines[p.pos].number)
	}
	return value, nil
}

type yamlLine struct {
	number, indent int
	text           string
}

type yamlParser struct {
	lines []yamlLine
	pos   int
}

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

func isItem(text string) bool { return text == "-" || strings.HasPrefix(text, "- ") }

func (p *yamlParser) block(indent int) (any, error) {
	line := p.lines[p.pos]
	if line.indent != indent {
		return nil, fmt.Errorf("line %d: unexpected indentation", line.number)
	}
	if isItem(line.text) {
		return p.sequence(indent)
	}
	return p.mapping(indent)
}

func (p *yamlParser) sequence(indent int) (any, error) {
	items := []any{}
	for p.pos < len(p.lines) {
		line := p.lines[p.pos]
		if line.indent < indent || (line.indent == indent && !isItem(line.text)) {
			break
		}
		if line.indent > indent {
			return nil, fmt.Errorf("line %d: unexpected indentation", line.number)
		}
		rest := strings.TrimLeft(line.text[1:], " ")
		if rest == "" {
			p.pos++
			if p.pos < len(p.lines) && p.lines[p.pos].indent > indent {
				item, err := p.block(p.lines[p.pos].indent)
				if err != nil {
					return nil, err
				}
				items = append(items, item)
			} else {
				items = append(items, "")
			}
			continue
		}
		if isItem(rest) {
			return nil, fmt.Errorf("line %d: a sequence inside a sequence item on one line is not read", line.number)
		}
		if _, _, isKey, err := splitKey(rest, line.number); err != nil {
			return nil, err
		} else if !isKey {
			item, err := scalar(rest, line.number)
			if err != nil {
				return nil, err
			}
			p.pos++
			items = append(items, item)
			continue
		}
		// "- key: value": the rest of the line is the first line of a mapping that is indented by the dash.
		p.lines[p.pos] = yamlLine{number: line.number, indent: indent + len(line.text) - len(rest), text: rest}
		item, err := p.mapping(p.lines[p.pos].indent)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (p *yamlParser) mapping(indent int) (any, error) {
	result := map[string]any{}
	for p.pos < len(p.lines) {
		line := p.lines[p.pos]
		if line.indent < indent || (line.indent == indent && isItem(line.text)) {
			break
		}
		if line.indent > indent {
			return nil, fmt.Errorf("line %d: unexpected indentation", line.number)
		}
		key, value, isKey, err := splitKey(line.text, line.number)
		if err != nil {
			return nil, err
		}
		if !isKey {
			return nil, fmt.Errorf("line %d: expected \"key: value\"", line.number)
		}
		if _, dup := result[key]; dup {
			return nil, fmt.Errorf("line %d: the key %q is given twice", line.number, key)
		}
		p.pos++
		switch {
		case value != "":
			parsed, err := scalar(value, line.number)
			if err != nil {
				return nil, err
			}
			result[key] = parsed
		case p.pos < len(p.lines) && p.lines[p.pos].indent > indent:
			nested, err := p.block(p.lines[p.pos].indent)
			if err != nil {
				return nil, err
			}
			result[key] = nested
		case p.pos < len(p.lines) && p.lines[p.pos].indent == indent && isItem(p.lines[p.pos].text):
			nested, err := p.sequence(indent)
			if err != nil {
				return nil, err
			}
			result[key] = nested
		default:
			result[key] = ""
		}
	}
	return result, nil
}

// splitKey splits "key: value" and "key:". isKey is false for a line that holds no key, such as a plain scalar.
func splitKey(text string, number int) (key, value string, isKey bool, err error) {
	if text == "" || strings.ContainsRune(`"'[{`, rune(text[0])) {
		return "", "", false, nil
	}
	cut := strings.Index(text, ": ")
	switch {
	case cut >= 0:
		key, value = text[:cut], strings.TrimLeft(text[cut+1:], " ")
	case strings.HasSuffix(text, ":"):
		key = strings.TrimSuffix(text, ":")
	default:
		return "", "", false, nil
	}
	if !keyPattern.MatchString(key) {
		return "", "", false, fmt.Errorf("line %d: the key %q is not read (letters, digits, _ - . only)", number, key)
	}
	return key, value, true, nil
}

// scalar reads a plain, a double quoted or a single quoted scalar, or a flow sequence of them.
func scalar(text string, number int) (any, error) {
	switch text[0] {
	case '"':
		return doubleQuoted(text, number)
	case '\'':
		return singleQuoted(text, number)
	case '[':
		return flowSequence(text, number)
	case '{', '&', '*', '!', '|', '>', '%', '@', '`':
		return nil, fmt.Errorf("line %d: %q starts a form of YAML that is not read", number, text[:1])
	}
	if strings.Contains(text, ": ") || strings.HasSuffix(text, ":") {
		return nil, fmt.Errorf("line %d: a plain value holds \": \"; put it in quotes", number)
	}
	return text, nil
}

func doubleQuoted(text string, number int) (string, error) {
	var out strings.Builder
	for i := 1; i < len(text); i++ {
		switch c := text[i]; c {
		case '\\':
			i++
			if i >= len(text) {
				return "", fmt.Errorf("line %d: the quote is not closed", number)
			}
			switch text[i] {
			case '"', '\\', '/':
				out.WriteByte(text[i])
			case 'n':
				out.WriteByte('\n')
			case 't':
				out.WriteByte('\t')
			default:
				return "", fmt.Errorf("line %d: the escape \\%c is not read", number, text[i])
			}
		case '"':
			if i != len(text)-1 {
				return "", fmt.Errorf("line %d: text after the closing quote", number)
			}
			return out.String(), nil
		default:
			out.WriteByte(c)
		}
	}
	return "", fmt.Errorf("line %d: the quote is not closed", number)
}

func singleQuoted(text string, number int) (string, error) {
	var out strings.Builder
	for i := 1; i < len(text); i++ {
		if text[i] != '\'' {
			out.WriteByte(text[i])
			continue
		}
		if i+1 < len(text) && text[i+1] == '\'' {
			out.WriteByte('\'')
			i++
			continue
		}
		if i != len(text)-1 {
			return "", fmt.Errorf("line %d: text after the closing quote", number)
		}
		return out.String(), nil
	}
	return "", fmt.Errorf("line %d: the quote is not closed", number)
}

func flowSequence(text string, number int) (any, error) {
	if !strings.HasSuffix(text, "]") {
		return nil, fmt.Errorf("line %d: the flow sequence is not closed on its line", number)
	}
	inner := strings.TrimSpace(text[1 : len(text)-1])
	items := []any{}
	if inner == "" {
		return items, nil
	}
	var parts []string
	start, quote := 0, byte(0)
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		switch {
		case quote != 0 && c == '\\' && quote == '"':
			i++
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\'') && strings.TrimSpace(inner[start:i]) == "":
			quote = c
		case quote == 0 && c == ',':
			parts = append(parts, inner[start:i])
			start = i + 1
		}
	}
	parts = append(parts, inner[start:])
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("line %d: an empty item in the flow sequence", number)
		}
		if strings.ContainsRune("[{", rune(part[0])) {
			return nil, fmt.Errorf("line %d: a flow sequence inside a flow sequence is not read", number)
		}
		item, err := scalar(part, number)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// cutComment removes a comment: "#" at the start of the line or after a space, outside quotes.
func cutComment(line string) string {
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote == '"' && c == '\\':
			i++
		case quote == '\'' && c == '\'' && i+1 < len(line) && line[i+1] == '\'':
			i++ // two single quotes in a single quoted scalar are one quote
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\'') && (i == 0 || strings.IndexByte(" [,", line[i-1]) >= 0 || (i >= 2 && line[i-1] == ' ')):
			quote = c
		case quote == 0 && c == '#' && (i == 0 || line[i-1] == ' '):
			return line[:i]
		}
	}
	return line
}
