package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"relaygen/internal/calc"
	"relaygen/internal/core"
	"relaygen/internal/report"
	"relaygen/internal/snapshot"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

type Server struct {
	dataDir  string
	mux      *http.ServeMux
	idxTmpl  *template.Template
	resTmpl  *template.Template
	registry []core.Protection
}

func NewServer(dataDir string) (*Server, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	idx, err := template.ParseFS(templateFS, "templates/index.html")
	if err != nil { return nil, err }
	res, err := template.ParseFS(templateFS, "templates/result.html")
	if err != nil { return nil, err }

	// Регистрация защит
	registry := []core.Protection{
		{Code: "87G", Name: "Продольная ДЗГ", MethodVersion: "demo-0.1", PUE: "п.103-108", Order101: true, Requires: []string{"generator", "ct", "faults"}, Applies: core.Always, Calc: calc.Calc87G},
		{Code: "51V", Name: "МТЗ с блокировкой по U", MethodVersion: "demo-0.1", PUE: "п.103-108", Requires: []string{"generator", "ct", "faults"}, Applies: core.Always, Calc: calc.Calc51V},
		{Code: "46", Name: "ТЗОП (обратная последовательность)", MethodVersion: "demo-0.1", PUE: "п.109-112", Order101: true, Requires: []string{"generator", "ct"}, Applies: core.Always, Calc: calc.Calc46},
		{Code: "51N", Name: "ЗЗ статора", MethodVersion: "demo-0.1", PUE: "п.113-115", Requires: []string{"neutral", "ct", "faults"}, Applies: core.Always, Calc: calc.Calc51N},
		{Code: "59", Name: "Повышение напряжения", MethodVersion: "demo-0.1", PUE: "п.116-118", Order101: true, Requires: []string{"generator", "vt"}, Applies: core.Always, Calc: calc.Calc59},
		{Code: "87GT", Name: "Дифференциальная защита блока", MethodVersion: "demo-0.1", PUE: "п.103-108", Requires: []string{"transformer"}, Applies: core.OnlyBlock, Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
			return &core.ProtectionResult{
				Code: "87GT", Name: "Дифференциальная защита блока", MethodVersion: "demo-0.1",
				Status: core.StatusMissingData, Unit: "А",
				Reason: "Методика ЭКРА не утверждена (Gate G0)",
				Warnings: []core.Warning{{Code: core.EData, Message: "Требуется Gate G0 (ТЗ §2)"}},
			}
		}},
		{Code: "87Q", Name: "Поперечная ДЗГ", MethodVersion: "demo-0.1", PUE: "п.103-108", Requires: []string{"generator"}, Applies: core.NeedBranches, Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
			return &core.ProtectionResult{Code: "87Q", Name: "Поперечная ДЗГ", Status: core.StatusMissingData, Unit: "А", Reason: "Методика ЭКРА не утверждена"}
		}},
		{Code: "40", Name: "Потеря возбуждения", MethodVersion: "demo-0.1", PUE: "п.119", Requires: []string{"generator"}, Applies: core.Always, Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
			return &core.ProtectionResult{Code: "40", Name: "Потеря возбуждения", Status: core.StatusMissingData, Unit: "Ом", Reason: "Методика ЭКРА не утверждена"}
		}},
		{Code: "49S", Name: "Перегрузка статора", MethodVersion: "demo-0.1", PUE: "п.109", Requires: []string{"generator"}, Applies: core.Always, Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
			return &core.ProtectionResult{Code: "49S", Name: "Перегрузка статора", Status: core.StatusMissingData, Unit: "А", Reason: "Тепловая модель ЭКРА не утверждена"}
		}},
		{Code: "49R", Name: "Перегрузка ротора", MethodVersion: "demo-0.1", PUE: "п.109", Requires: []string{"generator"}, Applies: core.Always, Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
			return &core.ProtectionResult{Code: "49R", Name: "Перегрузка ротора", Status: core.StatusMissingData, Unit: "А", Reason: "Тепловая модель ЭКРА не утверждена"}
		}},
	}

	s := &Server{
		dataDir:  dataDir,
		mux:      http.NewServeMux(),
		idxTmpl:  idx,
		resTmpl:  res,
		registry: registry,
	}
	s.mux.HandleFunc("/", s.handleIndex)
	s.mux.HandleFunc("/calculate", s.handleCalculate)
	s.mux.HandleFunc("/result/", s.handleResult)
	s.mux.HandleFunc("/download/", s.handleDownload)
	s.mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	return s, nil
}

func (s *Server) Start(addr string) (string, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil { return "", err }
	go func() {
		if err := http.Serve(ln, s.mux); err != nil {
			log.Printf("server stopped: %v", err)
		}
	}()
	return ln.Addr().String(), nil
}

func (s *Server) renderIndex(w http.ResponseWriter, in core.ProjectInputs, errs []string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.idxTmpl.Execute(w, map[string]any{
		"Inputs": in, "Errors": errs, "Registry": s.registry,
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.renderIndex(w, defaultInputs(), nil)
}

func (s *Server) handleCalculate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400); return
	}
	in := parseInputs(r)
	results := []*core.ProtectionResult{}
	for _, p := range s.registry {
		applies, reason := p.Applies(&in)
		if !applies {
			results = append(results, &core.ProtectionResult{
				Code: p.Code, Name: p.Name, MethodVersion: p.MethodVersion,
				Status: core.StatusNotApplicable, Unit: "А", Reason: reason,
			})
			continue
		}
		if !in.Selected[p.Code] {
			results = append(results, &core.ProtectionResult{
				Code: p.Code, Name: p.Name, MethodVersion: p.MethodVersion,
				Status: core.StatusNotSelected, Unit: "А",
			})
			continue
		}
		results = append(results, p.Calc(&in))
	}

	snap, err := snapshot.Build(in, results, false)
	if err != nil {
		http.Error(w, err.Error(), 500); return
	}

	path := filepath.Join(s.dataDir, snap.FileName("snap"))
	if err := os.WriteFile(path, []byte(snap.Canonical), 0o644); err != nil {
		log.Printf("save snapshot: %v", err)
	}
	http.Redirect(w, r, "/result/"+snap.SHA256, http.StatusSeeOther)
}

func (s *Server) handleResult(w http.ResponseWriter, r *http.Request) {
	sha := strings.TrimPrefix(r.URL.Path, "/result/")
	if sha == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther); return
	}
	snap, err := s.loadSnapshot(sha)
	if err != nil {
		http.Error(w, "snapshot not found: "+err.Error(), 404); return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.resTmpl.Execute(w, map[string]any{
		"Snapshot": snap, "GateG0Signed": snap.Meta.GateG0Signed,
	})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/download/"), "/")
	if len(parts) != 2 {
		http.Error(w, "bad request", 400); return
	}
	sha, format := parts[0], parts[1]
	snap, err := s.loadSnapshot(sha)
	if err != nil {
		http.Error(w, err.Error(), 404); return
	}
	prefix := sanitize(snap.Inputs.ProjectName)
	if prefix == "" { prefix = "project" }

	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_%s.json"`, prefix, sha[:12]))
		_, _ = w.Write([]byte(snap.Canonical))
	case "docx":
		data, err := report.BuildDOCX(snap)
		if err != nil { http.Error(w, err.Error(), 500); return }
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_%s.docx"`, prefix, sha[:12]))
		_, _ = w.Write(data)
	default:
		http.Error(w, "unknown format", 400)
	}
}

func (s *Server) loadSnapshot(sha string) (*snapshot.Snapshot, error) {
	files, _ := filepath.Glob(filepath.Join(s.dataDir, fmt.Sprintf("snap_*_%s.json", sha[:12])))
	if len(files) == 0 {
		return nil, fmt.Errorf("snapshot %s не найден", sha[:12])
	}
	data, err := os.ReadFile(files[0])
	if err != nil { return nil, err }
	var payload struct {
		Meta    snapshot.Meta             `json:"meta"`
		Inputs  core.ProjectInputs        `json:"inputs"`
		Results []*core.ProtectionResult  `json:"results"`
	}
	if err := json.Unmarshal(data, &payload); err != nil { return nil, err }
	return &snapshot.Snapshot{
		SHA256: sha, Canonical: string(data),
		Meta: payload.Meta, Inputs: payload.Inputs, Results: payload.Results,
	}, nil
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('_')
		}
	}
	return b.String()
}

func defaultInputs() core.ProjectInputs {
	return core.ProjectInputs{
		ProjectName: "Блок №1",
		Connection:  "block",
		Generator:   core.GeneratorInputs{S_nom: 100, U_nom: 10.5, P_nom: 80, CosPhi: 0.8, I2_dop_pu: 0.1, Branches: 1},
		Transformer: core.TransformerInputs{S_nom: 125, U_hv: 220, U_lv: 10.5, Uk: 0.105},
		CT:          core.CTInputs{K_tt_gen: 80, K_tt_tr_hv: 80, StepA: 0.01},
		VT:          core.VTInputs{K_vt: 100},
		Neutral:     core.NeutralInputs{Type: "isolated", I_c_sum: 2.0},
		Faults:      core.FaultInputs{Ik3_max_gen: 15000, Ik2_min_gen: 11000, Ik_gnd_min: 5.0, Ik3_max_hv: 8000},
		Selected: map[string]bool{
			"87G": true, "51V": true, "46": true, "51N": true, "59": true,
			"87GT": true, "87Q": false, "40": false, "49S": false, "49R": false,
		},
	}
}

func parseInputs(r *http.Request) core.ProjectInputs {
	getF := func(k string, def float64) float64 {
		v := r.FormValue(k)
		if v == "" { return def }
		f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		if err != nil { return def }
		return f
	}
	getI := func(k string, def int) int {
		v := r.FormValue(k)
		if v == "" { return def }
		i, err := strconv.Atoi(v)
		if err != nil { return def }
		return i
	}
	in := core.ProjectInputs{
		ProjectName: r.FormValue("project_name"),
		Developer:   r.FormValue("developer"),
		Checker:     r.FormValue("checker"),
		Connection:  r.FormValue("connection"),
		Generator: core.GeneratorInputs{
			S_nom: getF("g_s_nom", 100), U_nom: getF("g_u_nom", 10.5),
			P_nom: getF("g_p_nom", 80), CosPhi: getF("g_cos_phi", 0.8),
			I2_dop_pu: getF("g_i2_dop", 0.1), Branches: getI("g_branches", 1),
		},
		Transformer: core.TransformerInputs{
			S_nom: getF("t_s_nom", 125), U_hv: getF("t_u_hv", 220),
			U_lv: getF("t_u_lv", 10.5), Uk: getF("t_uk", 0.105),
		},
		CT: core.CTInputs{
			K_tt_gen: getF("ct_gen", 80), K_tt_tr_hv: getF("ct_hv", 80),
			StepA: getF("ct_step", 0.01),
		},
		VT:      core.VTInputs{K_vt: getF("vt_k", 100)},
		Neutral: core.NeutralInputs{Type: r.FormValue("neutral_type"), I_c_sum: getF("neutral_ic", 2.0)},
		Faults: core.FaultInputs{
			Ik3_max_gen: getF("fk_ik3max", 15000), Ik2_min_gen: getF("fk_ik2min", 11000),
			Ik_gnd_min: getF("fk_ikgnd", 5.0), Ik3_max_hv: getF("fk_ik3max_hv", 8000),
		},
		Selected: map[string]bool{},
	}
	for _, code := range []string{"87G", "87GT", "51V", "46", "49S", "51N", "59", "87Q", "40", "49R"} {
		in.Selected[code] = r.FormValue("sel_"+code) == "on"
	}
	_ = time.Now
	return in
}
