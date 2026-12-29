// Package messages is the catalogue of words people see. Code refers to a message by its id, so
// all the wording is in one place and can be translated.
package messages

import (
	_ "embed"
	"encoding/json"
	"errors"
	"strings"

	"gameshed/internal/code"
)

//go:embed en-GB.json
var enGB []byte

var catalogue = func() map[string]string {
	var m map[string]string
	if err := json.Unmarshal(enGB, &m); err != nil {
		panic("messages: en-GB.json: " + err.Error())
	}
	return m
}()

// Has reports whether the catalogue holds a message.
func Has(id string) bool { _, ok := catalogue[id]; return ok }

// Text returns a message, with {name} replaced by each parameter. An unknown id comes back as
// itself, which looks wrong enough to be noticed.
func Text(id string, params map[string]string) string {
	s, ok := catalogue[id]
	if !ok {
		return id
	}
	for k, v := range params {
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	return s
}

// ForError words an error, or gives the general message for one without a code.
func ForError(err error) string {
	var e *code.Error
	if errors.As(err, &e) {
		return Text(e.Code, e.Params)
	}
	return Text("error.unexpected", nil)
}
