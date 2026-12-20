package core

type Status string

const (
	StatusNotApplicable    Status = "not_applicable"
	StatusNotSelected      Status = "not_selected"
	StatusMissingData      Status = "missing_data"
	StatusValidationError  Status = "validation_error"
	StatusFail             Status = "fail"
	StatusPass             Status = "pass"
	StatusPassWithWarnings Status = "pass_with_warnings"
	StatusStale            Status = "stale"
)

type Severity string

const (
	EInput  Severity = "E_INPUT"
	ELogic  Severity = "E_LOGIC"
	ENorm   Severity = "E_NORM"
	EDevice Severity = "E_DEVICE"
	EData   Severity = "E_DATA"
	WEng    Severity = "W_ENG"
)

type Warning struct {
	Code    Severity `json:"code"`
	Message string   `json:"message"`
	Field   string   `json:"field,omitempty"`
}

type TraceStep struct {
	Label        string `json:"label"`
	Formula      string `json:"formula"`
	Substitution string `json:"substitution"`
	Result       string `json:"result"`
	Unit         string `json:"unit"`
	Ref          string `json:"ref,omitempty"`
}

type Check struct {
	Name      string  `json:"name"`
	Condition string  `json:"condition"`
	Threshold float64 `json:"threshold"`
	Actual    float64 `json:"actual"`
	Passed    bool    `json:"passed"`
	Unit      string  `json:"unit,omitempty"`
}

type Graph struct {
	Title  string  `json:"title"`
	XLabel string  `json:"x_label"`
	YLabel string  `json:"y_label"`
	SVG    string  `json:"svg"`
	Points []Point `json:"points,omitempty"`
	Series []string `json:"series,omitempty"`
}

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type ProtectionResult struct {
	Code           string      `json:"code"`
	Name           string      `json:"name"`
	MethodVersion  string      `json:"method_version"`
	Status         Status      `json:"status"`
	PrimaryValue   *float64    `json:"primary_value,omitempty"`
	SecondaryValue *float64    `json:"secondary_value,omitempty"`
	Unit           string      `json:"unit"`
	Trace          []TraceStep `json:"trace"`
	Checks         []Check     `json:"checks"`
	Warnings       []Warning   `json:"warnings"`
	Refs           []string    `json:"refs"`
	Reason         string      `json:"reason,omitempty"`
	Graphs []Graph `json:"graphs,omitempty"`
}

// ---- Входные данные (словарь ТЗ §8.1) ----

type ProjectInputs struct {
	ProjectName string
	Developer   string
	Checker     string

	Connection  string // "block" | "busbars"

	Generator   GeneratorInputs
	Transformer TransformerInputs
	CT          CTInputs
	VT          VTInputs
	Neutral     NeutralInputs
	Faults      FaultInputs

	Selected map[string]bool // код защиты -> выбрана
}

type GeneratorInputs struct {
	S_nom       float64 // МВА
	U_nom       float64 // кВ
	P_nom       float64 // МВт
	CosPhi      float64
	I2_dop_pu   float64 // о.е.
	Branches    int
	Xd_pu       float64 // Xd синхронное реактивное сопротивление, о.е.
	Xd_prime_pu float64 // X'd переходное реактивное сопротивление, о.е.
}

type TransformerInputs struct {
	S_nom float64 // МВА
	U_hv  float64 // кВ
	U_lv  float64 // кВ
	Uk    float64 // о.е.
}

type CTInputs struct {
	K_tt_gen   float64
	K_tt_tr_hv float64
	StepA      float64 // шаг уставки по току, А
}

type VTInputs struct {
	K_vt float64
}

type NeutralInputs struct {
	Type    string  // isolated | compensated | low_ohm | high_ohm
	I_c_sum float64 // А
}

type FaultInputs struct {
	Ik3_max_gen float64 // А
	Ik2_min_gen float64 // А
	Ik_gnd_min  float64 // А
	Ik3_max_hv  float64 // А
}
