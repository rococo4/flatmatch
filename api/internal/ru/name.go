package ru

import (
	"regexp"
	"strings"
)

type Name struct{ Dat, Ins string }

var simple = regexp.MustCompile(`^[А-ЯЁа-яё]{2,}$`)

var exceptions = map[string]Name{
	"илья":   {"Илье", "Ильёй"},
	"пётр":   {"Петру", "Петром"},
	"петр":   {"Петру", "Петром"},
	"лев":    {"Льву", "Львом"},
	"павел":  {"Павлу", "Павлом"},
	"любовь": {"Любови", "Любовью"},
}

func Decline(name string, female bool) Name {
	if forms, ok := exceptions[strings.ToLower(name)]; ok {
		return forms
	}
	if !simple.MatchString(name) {
		return Name{name, name}
	}

	runes := []rune(name)
	last, before := runes[len(runes)-1], runes[len(runes)-2]
	stem := string(runes[:len(runes)-1])
	switch {
	case last == 'а':
		ins := "ой"
		if strings.ContainsRune("жчшщц", before) {
			ins = "ей"
		}
		return Name{stem + "е", stem + ins}
	case last == 'я' && before == 'и':
		return Name{stem + "и", stem + "ей"}
	case last == 'я':
		return Name{stem + "е", stem + "ей"}
	case female:
		return Name{name, name}
	case last == 'й' || last == 'ь':
		return Name{stem + "ю", stem + "ем"}
	case strings.ContainsRune("бвгджзклмнпрстфхцчшщ", last):
		return Name{name + "у", name + "ом"}
	default:
		return Name{name, name}
	}
}
