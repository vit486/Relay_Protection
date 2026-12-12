package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"relaygen/internal/core"
)

const AppVersion = "0.1.0-demo"

type Meta struct {
	AppVersion     string    `json:"app_version"`
	MethodVersion  string    `json:"method_version"`
	CreatedAt      time.Time `json:"created_at"`
	GateG0Signed   bool      `json:"gate_g0_signed"`
	TerminalModel  string    `json:"terminal_model"`
}

type Snapshot struct {
	SHA256     string                     `json:"sha256"`
	Canonical  string                     `json:"-"`
	Meta       Meta                       `json:"meta"`
	Inputs     core.ProjectInputs         `json:"inputs"`
	Results    []*core.ProtectionResult   `json:"results"`
}

func Build(inputs core.ProjectInputs, results []*core.ProtectionResult, g0Signed bool) (*Snapshot, error) {
	meta := Meta{
		AppVersion:    AppVersion,
		MethodVersion: "demo-0.1 (НГТУ-2009, временно до Gate G0)",
		CreatedAt:     time.Now().UTC(),
		GateG0Signed:  g0Signed,
		TerminalModel: "ЭКРА (заглушка)",
	}
	payload := struct {
		Meta    Meta                   `json:"meta"`
		Inputs  core.ProjectInputs     `json:"inputs"`
		Results []*core.ProtectionResult `json:"results"`
	}{meta, inputs, results}

	buf, err := json.Marshal(payload) // для канонизации нужно сортировать, но структуры уже стабильны
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(buf)
	snap := &Snapshot{
		SHA256:    hex.EncodeToString(h[:]),
		Canonical: string(buf),
		Meta:      meta,
		Inputs:    inputs,
		Results:   results,
	}
	return snap, nil
}

func (s *Snapshot) FileName(prefix string) string {
	return fmt.Sprintf("%s_%s_%s.json", prefix, s.Meta.CreatedAt.Format("20060102-150405"), s.SHA256[:12])
}
