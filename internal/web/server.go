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

	"relaygen/internal/calc"
	"relaygen/internal/core"
	"relaygen/internal/methods"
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
	methods  map[string]*methods.Method
}

func NewServer(dataDir string) (*Server, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}

	idx, err := template.ParseFS(templateFS, "templates/index.html")
	if err != nil {
		return nil, err
	}
	res, err := template.ParseFS(templateFS, "templates/result.html")
	if err != nil {
		return nil, err
	}

	// Загрузка методик из methods/*.json (отсутствие файлов — не ошибка)
	mtds, err := methods.LoadDir("./methods")
	if err != nil {
		return nil, err
	}
	if len(mtds) == 0 {
		log.Println("methods/*.json не найдены — работаю на встроенных defaults")
	}

	registry := []core.Protection{
		// ===== Реализованные =====
		{Code: "87G", Name: "Продольная ДЗГ", MethodVersion: "ekra-to-4.1",
			PUE: "п. 103–108", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Calc87G(in, mtds["87G"])
			}},
		{Code: "46", Name: "ТЗОП (несимметричные КЗ)", MethodVersion: "ekra-to-4.4",
			PUE: "п. 109–112", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Calc46(in, mtds["46"])
			}},
		{Code: "51V", Name: "МТЗ с пуском по U", MethodVersion: "ekra-to-4.6",
			PUE: "п. 103–108", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Calc51V(in, mtds["51V"])
			}},
		{Code: "40", Name: "Потеря возбуждения (с контролем R)",
			MethodVersion: "ekra-to-4.12", PUE: "п. 119", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Calc40(in, mtds["40"])
			}},

		// ===== Заглушки (ждут методик) =====
		{Code: "87P", Name: "Поперечная ДЗГ", MethodVersion: "pending",
			PUE: "п. 103–108", Applies: core.NeedBranches,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("87P", "Поперечная ДЗГ", mtds["87P"])
			}},
		{Code: "87T", Name: "Дифзащита трансформатора блока", MethodVersion: "pending",
			PUE: "п. 103–108", Applies: core.OnlyBlock,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("87T", "Дифзащита блока", mtds["87T"])
			}},
		{Code: "51N", Name: "ЗЗ статора", MethodVersion: "pending",
			PUE: "п. 113–115", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("51N", "ЗЗ статора", mtds["51N"])
			}},
		{Code: "59", Name: "Повышение напряжения", MethodVersion: "pending",
			PUE: "п. 116–118", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("59", "Повышение U", mtds["59"])
			}},
		{Code: "49S", Name: "Перегрузка статора", MethodVersion: "pending",
			PUE: "п. 109", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("49S", "Перегрузка статора", mtds["49S"])
			}},
		{Code: "49R", Name: "Перегрузка ротора", MethodVersion: "pending",
			PUE: "п. 109", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("49R", "Перегрузка ротора", mtds["49R"])
			}},
		{Code: "81", Name: "Асинхронный режим / частота", MethodVersion: "pending",
			PUE: "п. 120", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("81", "Асинхронный режим", mtds["81"])
			}},
		{Code: "64R", Name: "Замыкание на землю ротора", MethodVersion: "pending",
			PUE: "п. 115", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("64R", "ЗЗ ротора", mtds["64R"])
			}},
		{Code: "26", Name: "Перевозбуждение (трансформатор)", MethodVersion: "pending",
			PUE: "п. 103–108", Applies: core.OnlyBlock,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("26", "Перевозбуждение", mtds["26"])
			}},
		{Code: "21G", Name: "Дистанционная защита генератора", MethodVersion: "pending",
			PUE: "п. 103–108", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("21G", "Дистанционная генератора", mtds["21G"])
			}},
		{Code: "ЗНЗОГ", Name: "Неравномерная загрузка обмоток", MethodVersion: "pending",
			PUE: "п. 109", Applies: core.NeedBranches,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("ЗНЗОГ", "Неравномерная загрузка", mtds["ЗНЗОГ"])
			}},
		{Code: "УРОВ", Name: "УРОВ генератора", MethodVersion: "pending",
			PUE: "п. 103–108", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("УРОВ", "УРОВ", mtds["УРОВ"])
			}},
		{Code: "КИН", Name: "Контроль исправности цепей U", MethodVersion: "pending",
			PUE: "п. 103–108", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("КИН", "КИН", mtds["КИН"])
			}},
		{Code: "КИВ", Name: "Контроль изоляции вводов", MethodVersion: "pending",
			PUE: "п. 103–108", Applies: core.OnlyBlock,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("КИВ", "КИВ", mtds["КИВ"])
			}},
		{Code: "49RTD", Name: "Контроль температуры", MethodVersion: "pending",
			PUE: "п. 109", Applies: core.Always,
			Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
				return calc.Stub("49RTD", "Температура", mtds["49RTD"])
			}},
	}

	s := &Server{
		dataDir:  dataDir,
		mux:      http.NewServeMux(),
		idxTmpl:  idx,
		resTmpl:  res,
		registry: registry,
		methods:  mtds,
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
	if err != nil {
		return "", err
	}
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
		http.Error(w, err.Error(), 400)
		return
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
		http.Error(w, err.Error(), 500)
		return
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
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	snap, err := s.loadSnapshot(sha)
	if err != nil {
		http.Error(w, "snapshot not found: "+err.Error(), 404)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.resTmpl.Execute(w, map[string]any{
		"Snapshot": snap, "GateG0Signed": snap.Meta.GateG0Signed,
	})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/download/"), "/")
	if len(parts) != 2 {
		http.Error(w, "bad request", 400)
		return
	}
	sha, format := parts[0], parts[1]
	snap, err := s.loadSnapshot(sha)
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	prefix := sanitize(snap.Inputs.ProjectName)
	if prefix == "" {
		prefix = "project"
	}

	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_%s.json"`, prefix, sha[:12]))
		_, _ = w.Write([]byte(snap.Canonical))
	case "docx":
		data, err := report.BuildDOCX(snap)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_%s.docx"`, prefix, sha[:12]))
		_, _ = w.Write(data)
	default:
		http.Error(w, "unknown format", 400)
	}
}

func (s *Server) loadSnapshot(sha string) (*snapshot.Snapshot, error) {
	if len(sha) < 12 {
		return nil, fmt.Errorf("bad sha")
	}
	files, _ := filepath.Glob(filepath.Join(s.dataDir, fmt.Sprintf("snap_*_%s.json", sha[:12])))
	if len(files) == 0 {
		return nil, fmt.Errorf("snapshot %s не найден", sha[:12])
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		return nil, err
	}
	var payload struct {
		Meta    snapshot.Meta            `json:"meta"`
		Inputs  core.ProjectInputs       `json:"inputs"`
		Results []*core.ProtectionResult `json:"results"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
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
		Generator: core.GeneratorInputs{
			S_nom: 100, U_nom: 10.5, P_nom: 80, CosPhi: 0.8,
			I2_dop_pu: 0.1, Branches: 1,
			Xd_pu: 1.8, Xd_prime_pu: 0.25,
		},
		Transformer: core.TransformerInputs{S_nom: 125, U_hv: 220, U_lv: 10.5, Uk: 0.105},
		CT:          core.CTInputs{K_tt_gen: 80, K_tt_tr_hv: 80, StepA: 0.01},
		VT:          core.VTInputs{K_vt: 100},
		Neutral:     core.NeutralInputs{Type: "isolated", I_c_sum: 2.0},
		Faults: core.FaultInputs{
			Ik3_max_gen: 15000, Ik2_min_gen: 11000,
			Ik_gnd_min: 5.0, Ik3_max_hv: 8000,
		},
		Selected: map[string]bool{
			"87G": true, "51V": true, "46": true, "51N": false, "59": false,
			"87T": false, "87P": false, "40": true, "49S": false, "49R": false,
			"81": false, "64R": false, "26": false, "21G": false,
			"ЗНЗОГ": false, "УРОВ": false, "КИН": false, "КИВ": false, "49RTD": false,
		},
	}
}

func parseInputs(r *http.Request) core.ProjectInputs {
	getF := func(k string, def float64) float64 {
		v := r.FormValue(k)
		if v == "" {
			return def
		}
		f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		if err != nil {
			return def
		}
		return f
	}
	getI := func(k string, def int) int {
		v := r.FormValue(k)
		if v == "" {
			return def
		}
		i, err := strconv.Atoi(v)
		if err != nil {
			return def
		}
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
			Xd_pu:       getF("g_xd", 1.8),
			Xd_prime_pu: getF("g_xd_prime", 0.25),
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

	codes := []string{
		"87G", "46", "51V", "40",
		"87P", "87T", "51N", "59", "49S", "49R",
		"81", "64R", "26", "21G", "ЗНЗОГ", "УРОВ",
		"КИН", "КИВ", "49RTD",
	}
	for _, code := range codes {
		in.Selected[code] = r.FormValue("sel_"+code) == "on"
	}
	return in
}

funcs := template.FuncMap{
    "safeHTML": func(s string) template.HTML { return template.HTML(s) },
}
idx, err := template.New("index.html").Funcs(funcs).ParseFS(templateFS, "templates/index.html")
if err != nil {
    return nil, err
}
res, err := template.New("result.html").Funcs(funcs).ParseFS(templateFS, "templates/result.html")
if err != nil {
    return nil, err
}
