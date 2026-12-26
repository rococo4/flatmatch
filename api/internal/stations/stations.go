// Package stations — справочник станций Москвы и округов, в которых они стоят.
// Станция на границе числится в обоих округах, главный — первый.
package stations

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

type Station struct {
	Name   string   `json:"name"`
	Okrugs []string `json:"okrugs"`
}

//go:embed stations.json
var raw []byte

var all, byName = load()

func load() ([]Station, map[string]Station) {
	var list []Station
	if err := json.Unmarshal(raw, &list); err != nil {
		panic(fmt.Sprintf("stations.json: %v", err))
	}
	index := make(map[string]Station, len(list))
	for _, s := range list {
		index[s.Name] = s
	}
	return list, index
}

func All() []Station { return all }

func Known(name string) bool {
	_, ok := byName[name]
	return ok
}

// Okrugs — округа станции, для незнакомой пусто.
func Okrugs(name string) []string { return byName[name].Okrugs }

// In — станции, которые стоят хотя бы в одном из округов.
func In(okrugs []string) []string {
	var out []string
	for _, s := range all {
		if slices.ContainsFunc(s.Okrugs, func(o string) bool { return slices.Contains(okrugs, o) }) {
			out = append(out, s.Name)
		}
	}
	return out
}
