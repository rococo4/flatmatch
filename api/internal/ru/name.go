// Package ru склоняет имена.
package ru

import (
	"regexp"
	"strings"
)

// Name — имя в падежах, которые нужны текстам: «отклик у Ани», «написать Ане»,
// «мэтч с Аней».
type Name struct{ Nom, Gen, Dat, Ins string }

// Склоняем только одно слово кириллицей: «Аня», но не «Аня Петрова» и не «Bob».
var simple = regexp.MustCompile(`^[А-ЯЁа-яё]{2,}$`)

var exceptions = map[string]Name{
	"илья":   {"Илья", "Ильи", "Илье", "Ильёй"},
	"пётр":   {"Пётр", "Петра", "Петру", "Петром"},
	"петр":   {"Петр", "Петра", "Петру", "Петром"},
	"лев":    {"Лев", "Льва", "Льву", "Львом"},
	"павел":  {"Павел", "Павла", "Павлу", "Павлом"},
	"любовь": {"Любовь", "Любови", "Любови", "Любовью"},
}

func Decline(name string, female bool) Name {
	if forms, ok := exceptions[strings.ToLower(name)]; ok {
		return forms
	}
	if !simple.MatchString(name) {
		return Name{name, name, name, name}
	}

	runes := []rune(name)
	last, before := runes[len(runes)-1], runes[len(runes)-2]
	stem := string(runes[:len(runes)-1])
	switch {
	case last == 'а':
		gen, ins := "ы", "ой"
		if strings.ContainsRune("гкхжчшщ", before) {
			gen = "и"
		}
		if strings.ContainsRune("жчшщц", before) {
			ins = "ей"
		}
		return Name{name, stem + gen, stem + "е", stem + ins}
	case last == 'я' && before == 'и': // Мария, но не Аня
		return Name{name, stem + "и", stem + "и", stem + "ей"}
	case last == 'я':
		return Name{name, stem + "и", stem + "е", stem + "ей"}
	case female: // Николь, Элен
		return Name{name, name, name, name}
	case last == 'й' || last == 'ь':
		return Name{name, stem + "я", stem + "ю", stem + "ем"}
	case strings.ContainsRune("бвгджзклмнпрстфхцчшщ", last):
		return Name{name, name + "а", name + "у", name + "ом"}
	default: // Али, Отто
		return Name{name, name, name, name}
	}
}
