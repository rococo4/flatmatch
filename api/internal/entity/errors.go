package entity

import (
	"errors"
	"slices"
	"strings"
)

type InvalidError struct{ Fields []string }

var (
	ErrNotFound      = errors.New("not found")
	ErrNotJoined     = errors.New("the questionnaire is not filled in yet")
	ErrBadImage      = errors.New("the file is not a jpeg or png image of a sane size")
	ErrTooManyPhotos = errors.New("too many photos are stored for this person")
)

func (e *InvalidError) Error() string { return "invalid fields: " + strings.Join(e.Fields, ", ") }

func invalid(checks map[string]bool) error {
	var fields []string
	for field, bad := range checks {
		if bad {
			fields = append(fields, field)
		}
	}
	if len(fields) == 0 {
		return nil
	}
	slices.Sort(fields)
	return &InvalidError{Fields: fields}
}
