// Package input reads the four input files of docs/spec.md (the measurement JSON, the manual classification ledger, the
// escalation records and the improvement records) and refuses what the section on input checks tells it to refuse.
//
// It checks the shape of each file and the references between them. It computes nothing from them: the counts and the
// tables are the work of later changes.
package input

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"github.com/shun2580/factory-lens/internal/timeutil"
)

// SupportedVersion is the only schema_version that the four inputs may carry.
const SupportedVersion = "1"

// Paths are the files named on the command line.
type Paths struct {
	Measurement, Ledger, Escalations, Improvements string
	FactoryHistory                                 string // a git repository; it is read for the stand-in times of improvements
}

// Loaded is what the report records of the inputs: the versions that the files declared.
type Loaded struct {
	MeasurementVersion, LedgerVersion, EscalationsVersion, ImprovementsVersion string
	CountingRulesVersion                                                       string
	Tasks                                                                      []Task // in the order of the measurement
	Ledger                                                                     []LedgerEntry
	Escalations                                                                []Escalation
	Improvements                                                               []Improvement // in the order of the records
}

// Refusal says which input is refused, where in it and why. Its text is the one line that the command prints.
type Refusal struct {
	File, Where, Reason string
}

// Error is the one line. The text of an input may reach it (an id, a version, a repository), and a text of an input can hold
// a line end, so the line is written with every control character as a visible escape; no input can add a line to the
// output of the command. A text without a control character is not changed.
func (r *Refusal) Error() string {
	if r.Where == "" {
		return visible(r.File + ": " + r.Reason)
	}
	return visible(r.File + ": " + r.Where + ": " + r.Reason)
}

// Visible is visible for a text that is not a refusal: the command writes the line of a fault with it.
func Visible(text string) string {
	return visible(text)
}

// visible writes the control characters of a text as escapes: a line end, a carriage return and a tab by their letter, any
// other character of C0 and C1, DEL, and the line and paragraph separators of Unicode (U+2028 and U+2029) by their code.
// The backslash is not escaped, so a line of a refusal that holds none of these is the line that it was.
func visible(text string) string {
	var out strings.Builder
	for _, r := range text {
		switch {
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\r':
			out.WriteString(`\r`)
		case r == '\t':
			out.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&out, `\x%02x`, r)
		case r >= 0x80 && r <= 0x9f, r == 0x2028, r == 0x2029:
			fmt.Fprintf(&out, `\u%04x`, r)
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// Load reads and checks the four files, in the order measurement, ledger, escalations, improvements, and then the
// references of the ledger. It returns a *Refusal for the first problem that it finds.
func Load(paths Paths) (*Loaded, error) {
	loaded := &Loaded{}

	measurement, err := readJSON(paths.Measurement)
	if err != nil {
		return nil, err
	}
	m := checker{file: paths.Measurement}
	index, err := m.measurement(measurement, loaded)
	if err != nil {
		return nil, err
	}

	ledger, err := readYAML(paths.Ledger)
	if err != nil {
		return nil, err
	}
	l := checker{file: paths.Ledger}
	entries, err := l.ledger(ledger, loaded)
	if err != nil {
		return nil, err
	}

	escalations, err := readYAML(paths.Escalations)
	if err != nil {
		return nil, err
	}
	records, err := checker{file: paths.Escalations}.escalations(escalations, loaded)
	if err != nil {
		return nil, err
	}

	improvements, err := readYAML(paths.Improvements)
	if err != nil {
		return nil, err
	}
	if err := (checker{file: paths.Improvements}).improvements(improvements, loaded); err != nil {
		return nil, err
	}

	if err := l.references(entries, index, records); err != nil {
		return nil, err
	}
	if err := (checker{file: paths.Escalations}).recordIDs(index, loaded.Escalations); err != nil {
		return nil, err
	}
	if err := l.oneStage(entries, records); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		loaded.Ledger = append(loaded.Ledger, LedgerEntry{Task: entry.task, EventID: entry.event, CauseStage: entry.stage})
	}
	info, err := os.Stat(paths.FactoryHistory)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, &Refusal{File: paths.FactoryHistory, Reason: "the directory does not exist"}
	case err != nil:
		return nil, &Refusal{File: paths.FactoryHistory, Reason: "the directory cannot be read"}
	case !info.IsDir():
		return nil, &Refusal{File: paths.FactoryHistory, Reason: "is not a directory"}
	}
	if err := standIns(paths.FactoryHistory, loaded.Improvements); err != nil {
		return nil, err
	}
	return loaded, nil
}

func readFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, &Refusal{File: path, Reason: "the file does not exist"}
	case err != nil:
		return nil, &Refusal{File: path, Reason: "the file cannot be read"}
	}
	return data, nil
}

func readJSON(path string) (any, error) {
	data, err := readFile(path)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, &Refusal{File: path, Reason: "not JSON"}
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, &Refusal{File: path, Reason: "text after the JSON value"}
	}
	return value, nil
}

func readYAML(path string) (any, error) {
	data, err := readFile(path)
	if err != nil {
		return nil, err
	}
	value, err := parseYAML(data)
	if err != nil {
		return nil, &Refusal{File: path, Reason: "not YAML that is read here: " + err.Error()}
	}
	return value, nil
}

// checker holds the file that is checked and says where a problem is.
type checker struct{ file string }

func (c checker) refuse(where, format string, args ...any) error {
	return &Refusal{File: c.file, Where: where, Reason: fmt.Sprintf(format, args...)}
}

func join(where, name string) string {
	if where == "" {
		return name
	}
	return where + "." + name
}

func at(where string, index int) string { return fmt.Sprintf("%s[%d]", where, index) }

func (c checker) object(value any, where string) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, c.refuse(where, "must be an object")
	}
	return object, nil
}

// get returns a member that must be there.
func (c checker) get(object map[string]any, where, name string) (any, error) {
	value, ok := object[name]
	if !ok {
		return nil, c.refuse(join(where, name), "required item is missing")
	}
	return value, nil
}

func (c checker) list(object map[string]any, where, name string) ([]any, error) {
	value, err := c.get(object, where, name)
	if err != nil {
		return nil, err
	}
	items, ok := value.([]any)
	if !ok {
		return nil, c.refuse(join(where, name), "must be a list")
	}
	return items, nil
}

// unknown is how the measurement script writes a value that it could not get. It is read as a missing value.
func unknown(text string) bool { return text == "?" || text == "不明" }

// text reads a member that is a non-empty text. With allowUnknown, "?" and "不明" are accepted as a missing value.
func (c checker) text(object map[string]any, where, name string, allowUnknown bool) (string, error) {
	value, err := c.get(object, where, name)
	if err != nil {
		return "", err
	}
	text, ok := value.(string)
	if !ok || text == "" {
		return "", c.refuse(join(where, name), "must be a non-empty text")
	}
	if unknown(text) && !allowUnknown {
		return "", c.refuse(join(where, name), "a value that is not known cannot be given here")
	}
	return text, nil
}

func (c checker) enum(object map[string]any, where, name string, allowUnknown bool, values ...string) (string, error) {
	text, err := c.text(object, where, name, allowUnknown)
	if err != nil {
		return "", err
	}
	if unknown(text) {
		return text, nil
	}
	for _, value := range values {
		if text == value {
			return text, nil
		}
	}
	return "", c.refuse(join(where, name), "%q is not one of: %s", text, strings.Join(values, ", "))
}

func (c checker) time(object map[string]any, where, name string, allowUnknown bool) error {
	text, err := c.text(object, where, name, allowUnknown)
	if err != nil {
		return err
	}
	if unknown(text) {
		return nil
	}
	if _, err := timeutil.Parse(text); err != nil {
		return c.refuse(join(where, name), "%v", err)
	}
	return nil
}

func (c checker) whole(object map[string]any, where, name string) (int64, error) {
	value, err := c.get(object, where, name)
	if err != nil {
		return 0, err
	}
	number, ok := value.(json.Number)
	if !ok {
		return 0, c.refuse(join(where, name), "must be a whole number of 1 or more")
	}
	n, err := number.Int64()
	if err != nil || n < 1 {
		return 0, c.refuse(join(where, name), "must be a whole number of 1 or more")
	}
	return n, nil
}

// wholeOrUnknown checks a member that is a whole number of 1 or more, or a value that is not known.
func (c checker) wholeOrUnknown(object map[string]any, where, name string) error {
	if value, present := object[name]; present {
		if text, ok := value.(string); ok && unknown(text) {
			return nil
		}
	}
	_, err := c.whole(object, where, name)
	return err
}

// version reads schema_version, which must be present and the supported one.
func (c checker) version(object map[string]any) (string, error) {
	value, err := c.get(object, "", "schema_version")
	if err != nil {
		return "", err
	}
	text, ok := value.(string)
	if number, isNumber := value.(json.Number); isNumber {
		text, ok = number.String(), true
	}
	if !ok || text != SupportedVersion {
		// A version that is a text, a number or a truth value is written as it is. An object or a list is not: only its type is
		// named, so that nothing of what it holds reaches the line.
		switch value.(type) {
		case map[string]any:
			return "", c.refuse("schema_version", "the version is not supported: it is an object (supported: %s)", SupportedVersion)
		case []any:
			return "", c.refuse("schema_version", "the version is not supported: it is a list (supported: %s)", SupportedVersion)
		}
		return "", c.refuse("schema_version", "the version %v is not supported (supported: %s)", value, SupportedVersion)
	}
	return text, nil
}

var taskID = regexp.MustCompile(`^(\S+/\S+)#([1-9][0-9]*)$`)

// taskText reads "repository#issue_number", the way that the ledger and the escalation records name a task.
func (c checker) taskText(value any, where string) (string, error) {
	text, ok := value.(string)
	if !ok || !taskID.MatchString(text) {
		return "", c.refuse(where, "must be a task written as repository#issue_number")
	}
	return text, nil
}

// each runs check over the items of a list of objects.
func (c checker) each(items []any, where string, check func(object map[string]any, where string) error) error {
	for i, item := range items {
		object, err := c.object(item, at(where, i))
		if err != nil {
			return err
		}
		if err := check(object, at(where, i)); err != nil {
			return err
		}
	}
	return nil
}
