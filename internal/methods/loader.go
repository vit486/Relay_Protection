package methods

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Source struct {
	Document string `json:"document"`
	Revision string `json:"revision"`
	Section  string `json:"section"`
	Pages    []int  `json:"pages"`
}

type SettingRange struct {
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Step    float64 `json:"step"`
	Default float64 `json:"default"`
	Unit    string  `json:"unit"`
}

type GraphDef struct {
	Type  string `json:"type"`
	Label string `json:"label"`
}

type Method struct {
	Code          string                   `json:"code"`
	Name          string                   `json:"name"`
	MethodVersion string                   `json:"method_version"`
	Source        Source                   `json:"source"`
	PUERefs       []string                 `json:"pue_refs"`
	Coefficients  map[string]float64       `json:"coefficients"`
	Settings      map[string]SettingRange  `json:"settings_ranges"`
	Graphs        []GraphDef               `json:"graphs"`
	Implemented   bool                     `json:"implemented"`
}

// LoadDir читает все methods/*.json. Отсутствующие файлы — не ошибка.
func LoadDir(dir string) (map[string]*Method, error) {
	out := map[string]*Method{}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		var m Method
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out[m.Code] = &m
	}
	return out, nil
}
