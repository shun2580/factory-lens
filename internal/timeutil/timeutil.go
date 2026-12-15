// Package timeutil holds the rules of the specification for times: RFC 3339 in UTC in JSON, Japan time in Markdown.
package timeutil

import (
	"errors"
	"strings"
	"time"
)

// jst is Japan time. It has no daylight saving time, so a fixed offset needs no time zone database.
var jst = time.FixedZone("JST", 9*60*60)

// Parse reads an RFC 3339 time with a "Z" or an offset. A fraction of a second is refused: the report writes whole seconds.
func Parse(text string) (time.Time, error) {
	if strings.Contains(text, ".") {
		return time.Time{}, errors.New("a time has no fraction of a second")
	}
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, errors.New("not a time in RFC 3339")
	}
	return t, nil
}

// UTC reads an RFC 3339 time and writes it in UTC with "Z", the form of every time of the JSON report.
func UTC(text string) (string, error) {
	t, err := Parse(text)
	if err != nil {
		return "", err
	}
	return t.UTC().Format("2006-01-02T15:04:05Z"), nil
}

// JST writes a time of the JSON report (UTC with "Z") in Japan time, the form of every time of the Markdown report.
func JST(utc string) (string, error) {
	t, err := Parse(utc)
	if err != nil {
		return "", err
	}
	return t.In(jst).Format("2006-01-02 15:04:05 -07:00"), nil
}
