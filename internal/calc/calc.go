package calc

import (
	"fmt"
	"math"

	"relaygen/internal/core"
)

const (
	methodVersion = "demo-0.1 (НГТУ-2009, временно до Gate G0)"
	pueDefault    = "Приказ Минэнерго №101, п. 103-120"
)

func warnTemp() core.Warning {
	return core.Warning{
		Code:    core.WEng,
		Message: "Временная инженерная формула. Методика ЭКРА не утверждена (Gate G0). Заменить перед приёмкой.",
	}
}

func nominalCurrent(S_mva, U_kv float64) float64 {
	return S_mva / (math.Sqrt(3) * U_kv) * 1000.0
}

func roundUp(v, step float64) float64 {
	if step <= 0 {
		return v
	}
	return math.Ceil(v/step) * step
}

func fptr(v float64) *float64 { return &v }

func stub(code, name, reason string) *core.ProtectionResult {
	return &core.ProtectionResult{
		Code: code, Name: name, MethodVersion: methodVersion,
		Status: core.StatusMissingData, Unit: "А",
		Reason: reason,
		Warnings: []core.Warning{{
			Code:    core.EData,
			Message: "Методика ЭКРА не утверждена. Требуется Gate G0 (ТЗ §2).",
		}},
		Refs: []string{pueDefault},
	}
}

// -------- 87G: продольная ДЗГ --------
func Calc87G(in *core.ProjectInputs) *core.ProtectionResult {
	g, ct, f := in.Generator, in.CT, in.Faults
	I_nom := nominalCurrent(g.S_nom, g.U_nom)
	k_otc := 1.3
	I_set := k_otc * I_nom
	I_set_sec := I_set / ct.K_tt_gen
	I_set_step := roundUp(I_set_sec, ct.StepA)
	I_set_prim_rounded := I_set_step * ct.K_tt_gen
	K_ch := 0.0
	if I_set_prim_rounded > 0 {
		K_ch = f.Ik2_min_gen / I_set_prim_rounded
	}
	res := &core.ProtectionResult{
		Code: "87G", Name: "Продольная ДЗГ", MethodVersion: methodVersion,
		Status: core.StatusPassWithWarnings,
		PrimaryValue: fptr(I_set_prim_rounded), SecondaryValue: fptr(I_set_step),
		Unit: "А",
		Refs: []string{"Приказ Минэнерго №101, п. 103-108", "НГТУ-2009 §5.3 (временно)"},
		Warnings: []core.Warning{warnTemp()},
		Trace: []core.TraceStep{
			{"Номинальный ток генератора", "Iном = Sном / (√3·Uном)",
				fmt.Sprintf("%g / (√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТЗ §8.2"},
			{"Первичная уставка", "Iсз = Котс · Iном",
				fmt.Sprintf("1.3 · %.2f", I_nom),
				fmt.Sprintf("%.2f", I_set), "А", "НГТУ §5.3 (временно)"},
			{"Вторичная уставка", "Iср = Iсз / Kтт",
				fmt.Sprintf("%.2f / %g", I_set, ct.K_tt_gen),
				fmt.Sprintf("%.3f", I_set_sec), "А", "ТЗ §10"},
			{"Округление до шага", "Iср' = ceil(Iср/шаг)·шаг",
				fmt.Sprintf("ceil(%.3f/%g)·%g", I_set_sec, ct.StepA, ct.StepA),
				fmt.Sprintf("%.3f", I_set_step), "А", "ТЗ §10"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч ≥ 2", ">=", 2.0, round2(K_ch), K_ch >= 2.0, "о.е."},
		},
	}
	if !res.Checks[0].Passed {
		res.Status = core.StatusFail
	}
	return res
}

// -------- 51V: МТЗ с блокировкой по напряжению --------
func Calc51V(in *core.ProjectInputs) *core.ProtectionResult {
	g, ct, f := in.Generator, in.CT, in.Faults
	I_nom := nominalCurrent(g.S_nom, g.U_nom)
	k_otc := 1.3
	I_set := k_otc * I_nom
	I_set_sec := I_set / ct.K_tt_gen
	I_set_step := roundUp(I_set_sec, ct.StepA)
	I_set_prim_rounded := I_set_step * ct.K_tt_gen
	K_ch := 0.0
	if I_set_prim_rounded > 0 {
		K_ch = f.Ik2_min_gen / I_set_prim_rounded
	}
	res := &core.ProtectionResult{
		Code: "51V", Name: "МТЗ с блокировкой по U", MethodVersion: methodVersion,
		Status: core.StatusPassWithWarnings,
		PrimaryValue: fptr(I_set_prim_rounded), SecondaryValue: fptr(I_set_step),
		Unit: "А",
		Refs: []string{"Приказ Минэнерго №101, п. 103-108"},
		Warnings: []core.Warning{warnTemp()},
		Trace: []core.TraceStep{
			{"Номинальный ток", "Iном = Sном / (√3·Uном)",
				fmt.Sprintf("%g / (√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТЗ §8.2"},
			{"Первичная уставка", "Iсз = Котс · Iном",
				fmt.Sprintf("1.3 · %.2f", I_nom),
				fmt.Sprintf("%.2f", I_set), "А", "инженерная формула"},
			{"Вторичная уставка", "Iср = Iсз / Kтт",
				fmt.Sprintf("%.2f / %g", I_set, ct.K_tt_gen),
				fmt.Sprintf("%.3f", I_set_sec), "А", "ТЗ §10"},
			{"Округление", "Iср' = ceil(Iср/шаг)·шаг",
				fmt.Sprintf("ceil(%.3f/%g)·%g", I_set_sec, ct.StepA, ct.StepA),
				fmt.Sprintf("%.3f", I_set_step), "А", "ТЗ §10"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч ≥ 1.5", ">=", 1.5, round2(K_ch), K_ch >= 1.5, "о.е."},
		},
	}
	if !res.Checks[0].Passed {
		res.Status = core.StatusFail
	}
	return res
}

// -------- 46: ТЗОП --------
func Calc46(in *core.ProjectInputs) *core.ProtectionResult {
	g, ct := in.Generator, in.CT
	I_nom := nominalCurrent(g.S_nom, g.U_nom)
	k_otc := 1.2
	I2_dop_prim := g.I2_dop_pu * I_nom
	I_set := k_otc * I2_dop_prim
	I_set_sec := I_set / ct.K_tt_gen
	I_set_step := roundUp(I_set_sec, ct.StepA)
	I_set_prim_rounded := I_set_step * ct.K_tt_gen
	return &core.ProtectionResult{
		Code: "46", Name: "ТЗОП (обратная последовательность)", MethodVersion: methodVersion,
		Status: core.StatusPassWithWarnings,
		PrimaryValue: fptr(I_set_prim_rounded), SecondaryValue: fptr(I_set_step),
		Unit: "А",
		Refs: []string{"Приказ Минэнерго №101, п. 109-112"},
		Warnings: []core.Warning{warnTemp()},
		Trace: []core.TraceStep{
			{"Номинальный ток", "Iном = Sном / (√3·Uном)",
				fmt.Sprintf("%g / (√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТЗ §8.2"},
			{"Допустимый ток обратной последовательности",
				"I2доп = (I2доп)о.е. · Iном",
				fmt.Sprintf("%g · %.2f", g.I2_dop_pu, I_nom),
				fmt.Sprintf("%.2f", I2_dop_prim), "А", "паспорт генератора"},
			{"Первичная уставка", "Iсз = Котс · I2доп",
				fmt.Sprintf("1.2 · %.2f", I2_dop_prim),
				fmt.Sprintf("%.2f", I_set), "А", "инженерная формула"},
			{"Вторичная уставка", "Iср = Iсз / Kтт",
				fmt.Sprintf("%.2f / %g", I_set, ct.K_tt_gen),
				fmt.Sprintf("%.3f", I_set_sec), "А", "ТЗ §10"},
			{"Округление", "ceil(Iср/шаг)·шаг",
				fmt.Sprintf("ceil(%.3f/%g)·%g", I_set_sec, ct.StepA, ct.StepA),
				fmt.Sprintf("%.3f", I_set_step), "А", "ТЗ §10"},
		},
	}
}

// -------- 51N: ЗЗ статора --------
func Calc51N(in *core.ProjectInputs) *core.ProtectionResult {
	n, ct := in.Neutral, in.CT
	k_otc := 2.0
	var I_set float64
	var ref string
	switch n.Type {
	case "isolated":
		I_set = k_otc * n.I_c_sum
		ref = "изолированная нейтраль, Iсз = 2·IсΣ"
	case "compensated":
		I_set = k_otc * n.I_c_sum * 0.1
		ref = "компенсированная нейтраль, Iсз = 2·0.1·IсΣ"
	default:
		return stub("51N", "ЗЗ статора",
			"Для выбранного типа нейтрали требуется методика ЭКРА (Gate G0)")
	}
	I_set_sec := I_set / ct.K_tt_gen
	I_set_step := roundUp(I_set_sec, ct.StepA)
	I_set_prim_rounded := I_set_step * ct.K_tt_gen
	K_ch := 0.0
	if I_set_prim_rounded > 0 {
		K_ch = in.Faults.Ik_gnd_min / I_set_prim_rounded
	}
	res := &core.ProtectionResult{
		Code: "51N", Name: "Замыкание на землю статора", MethodVersion: methodVersion,
		Status: core.StatusPassWithWarnings,
		PrimaryValue: fptr(I_set_prim_rounded), SecondaryValue: fptr(I_set_step),
		Unit: "А",
		Refs: []string{"Приказ Минэнерго №101, п. 113-115"},
		Warnings: []core.Warning{warnTemp()},
		Trace: []core.TraceStep{
			{"Первичная уставка", "Iсз = Котс · IсΣ",
				fmt.Sprintf("%g · %g", k_otc, n.I_c_sum),
				fmt.Sprintf("%.3f", I_set), "А", ref},
			{"Вторичная уставка", "Iср = Iсз / Kтт",
				fmt.Sprintf("%.3f / %g", I_set, ct.K_tt_gen),
				fmt.Sprintf("%.3f", I_set_sec), "А", "ТЗ §10"},
			{"Округление", "ceil(Iср/шаг)·шаг",
				fmt.Sprintf("ceil(%.3f/%g)·%g", I_set_sec, ct.StepA, ct.StepA),
				fmt.Sprintf("%.3f", I_set_step), "А", "ТЗ §10"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч ≥ 1.5", ">=", 1.5, round2(K_ch), K_ch >= 1.5, "о.е."},
		},
	}
	if !res.Checks[0].Passed {
		res.Status = core.StatusFail
	}
	return res
}

// -------- 59: повышение напряжения --------
func Calc59(in *core.ProjectInputs) *core.ProtectionResult {
	g, vt := in.Generator, in.VT
	k_otc := 1.1
	U_set := k_otc * g.U_nom
	U_set_sec := U_set / vt.K_vt * 1000.0 / 1000.0 // В -> В вторичное (Kv = Uперв/Uвтор)
	U_set_sec = U_set / vt.K_vt * 1000.0           // переведём кВ в В
	return &core.ProtectionResult{
		Code: "59", Name: "Повышение напряжения", MethodVersion: methodVersion,
		Status: core.StatusPassWithWarnings,
		PrimaryValue: fptr(U_set * 1000.0), SecondaryValue: fptr(U_set_sec),
		Unit: "В",
		Refs: []string{"Приказ Минэнерго №101, п. 116-118"},
		Warnings: []core.Warning{warnTemp()},
		Trace: []core.TraceStep{
			{"Первичная уставка", "Uсз = Котс · Uном",
				fmt.Sprintf("1.1 · %g", g.U_nom),
				fmt.Sprintf("%.3f", U_set), "кВ", "инженерная формула"},
			{"Вторичная уставка", "Uср = Uсз · 1000 / Kвн",
				fmt.Sprintf("%.3f · 1000 / %g", U_set, vt.K_vt),
				fmt.Sprintf("%.2f", U_set_sec), "В", "ТЗ §10"},
		},
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
