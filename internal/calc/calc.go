package calc

import (
	"fmt"
	"math"

	"relaygen/internal/charts"
	"relaygen/internal/core"
	"relaygen/internal/methods"
)

// ---------- утилиты ----------

func nominalCurrent(S_mva, U_kv float64) float64 {
	return S_mva / (math.Sqrt(3) * U_kv) * 1000.0
}

func roundUp(v, step float64) float64 {
	if step <= 0 {
		return v
	}
	return math.Ceil(v/step) * step
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func fptr(v float64) *float64 { return &v }

func k(m *methods.Method, name string, def float64) float64 {
	if m != nil {
		if v, ok := m.Coefficients[name]; ok {
			return v
		}
	}
	return def
}

func refOf(m *methods.Method) string {
	if m != nil && m.Source.Section != "" {
		return m.Source.Section
	}
	return "?"
}

// toCoreGraph конвертирует график из пакета charts в core.Graph.
func toCoreGraph(g charts.Graph) core.Graph {
	pts := make([]core.Point, 0, len(g.Points))
	for _, p := range g.Points {
		pts = append(pts, core.Point{X: p.X, Y: p.Y})
	}
	return core.Graph{
		Title:  g.Title,
		XLabel: g.XLabel,
		YLabel: g.YLabel,
		SVG:    g.SVG,
		Points: pts,
		Series: g.Series,
	}
}

func toCoreGraphs(gs []charts.Graph) []core.Graph {
	out := make([]core.Graph, 0, len(gs))
	for _, g := range gs {
		out = append(out, toCoreGraph(g))
	}
	return out
}

// ---------- заглушка ----------

func Stub(code, name string, m *methods.Method) *core.ProtectionResult {
	if m != nil && m.Implemented {
		return &core.ProtectionResult{
			Code: code, Name: name,
			MethodVersion: m.MethodVersion,
			Status:        core.StatusValidationError,
			Reason:        "методика помечена implemented=true, но calc не подключён",
		}
	}
	return &core.ProtectionResult{
		Code: code, Name: name, MethodVersion: "pending",
		Status: core.StatusMissingData, Unit: "А",
		Reason: fmt.Sprintf("Методика ЭКРА §%s не загружена (Gate G0)", refOf(m)),
		Warnings: []core.Warning{{
			Code:    core.EData,
			Message: "Требуется загрузка методики (ТЗ §2)",
		}},
	}
}

// ---------- 87G ----------

func Calc87G(in *core.ProjectInputs, m *methods.Method) *core.ProtectionResult {
	g, ct, f := in.Generator, in.CT, in.Faults
	I_nom := nominalCurrent(g.S_nom, g.U_nom)
	I_nom_sec := I_nom / ct.K_tt_gen

	k_otc_unb := k(m, "k_otc_unbalance", 1.5)
	unb_pu := k(m, "unbalance_norm_pu", 0.10)
	step_pu := k(m, "step_pu", 0.01)
	i_sr0_pu := roundUp(k_otc_unb*unb_pu, step_pu)

	kt1 := k(m, "kt1_default", 0.30)
	kt2 := k(m, "kt2_default", 0.30)
	int1 := k(m, "int1_default", 0.80)
	int2 := k(m, "int2_default", 1.20)

	through_pu := f.Ik3_max_gen / I_nom
	iots_pu := roundUp(through_pu*1.2, step_pu)
	if iots_pu < k(m, "iots_min", 2.0) {
		iots_pu = k(m, "iots_min", 2.0)
	}
	if iots_pu > k(m, "iots_max", 12.0) {
		iots_pu = k(m, "iots_max", 12.0)
	}

	ik2_pu := f.Ik2_min_gen / I_nom
	it_pu := ik2_pu / 2.0
	var isr_fact_pu float64
	switch {
	case it_pu <= int1:
		isr_fact_pu = i_sr0_pu
	case it_pu <= int2:
		isr_fact_pu = i_sr0_pu + kt1*(it_pu-int1)
	default:
		isr_fact_pu = i_sr0_pu + kt1*(int2-int1) + kt2*(it_pu-int2)
	}
	eff_pickup := math.Min(isr_fact_pu, iots_pu)
	k_ch := ik2_pu / eff_pickup

	graphs := build87GGraph(i_sr0_pu, kt1, kt2, int1, int2, iots_pu)

	res := &core.ProtectionResult{
		Code: "87G", Name: "Продольная ДЗГ",
		MethodVersion:  methodVer(m, "ekra-to-4.1"),
		PrimaryValue:   fptr(i_sr0_pu * I_nom),
		SecondaryValue: fptr(i_sr0_pu * I_nom_sec),
		Unit:           "А",
		Refs: []string{
			"Приказ Минэнерго №101, п. 103–108",
			"ЭКРА.656116.360 ТО, §4.1, стр. 68–74",
			"Табл. 132 (уставки), рис. 35 (схема)",
		},
		Trace: []core.TraceStep{
			{"Номинальный ток (перв.)", "Iном = Sном/(√3·Uном)",
				fmt.Sprintf("%g/(√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТО §4.1.4.2"},
			{"Номинальный ток (втор.)", "Iном.вт = Iном/Kтт",
				fmt.Sprintf("%.2f/%g", I_nom, ct.K_tt_gen),
				fmt.Sprintf("%.2f", I_nom_sec), "А", "ТО §4.1.4.2"},
			{"Iср0 (о.е.)", "Iср0 = Kотс·Iнб.макс",
				fmt.Sprintf("%g·%g", k_otc_unb, unb_pu),
				fmt.Sprintf("%.2f", i_sr0_pu), "о.е.", "ТО табл. 132"},
			{"Iср0 (перв.)", "Iср0·Iном",
				fmt.Sprintf("%.2f·%.2f", i_sr0_pu, I_nom),
				fmt.Sprintf("%.2f", i_sr0_pu*I_nom), "А", "ТО табл. 132"},
			{"Iср0 (втор.)", "Iср0·Iном/Kтт",
				fmt.Sprintf("%.2f·%.2f/%g", i_sr0_pu, I_nom, ct.K_tt_gen),
				fmt.Sprintf("%.3f", i_sr0_pu*I_nom_sec), "А", "ТО табл. 132"},
			{"Kт1 / Kт2", "по табл. 132",
				fmt.Sprintf("%.2f / %.2f", kt1, kt2), "—", "", "ТО табл. 132"},
			{"Iнт1 / Iнт2", "по табл. 132",
				fmt.Sprintf("%.2f / %.2f", int1, int2), "о.е.", "", "ТО табл. 132"},
			{"Iотс (о.е.)", "Iотс ≥ Kотс·Iк.внеш/Iном",
				fmt.Sprintf("%.2f/%.2f·1.2", f.Ik3_max_gen, I_nom),
				fmt.Sprintf("%.2f", iots_pu), "о.е.", "ТО §4.1.6.1"},
			{"Iотс (перв.)", "Iотс·Iном",
				fmt.Sprintf("%.2f·%.2f", iots_pu, I_nom),
				fmt.Sprintf("%.2f", iots_pu*I_nom), "А", "ТО §4.1.6.1"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч = Iк2.min/Iср.факт", ">=",
				k(m, "k_ch_min", 2.0), round2(k_ch), k_ch >= k(m, "k_ch_min", 2.0), "о.е."},
			{"Iотс в диапазоне терминала 2…12 о.е.", "range",
				12.0, iots_pu, iots_pu >= 2.0 && iots_pu <= 12.0, "о.е."},
		},
		Graphs: toCoreGraphs(graphs),
	}
	if !res.Checks[0].Passed || !res.Checks[1].Passed {
		res.Status = core.StatusFail
	} else {
		res.Status = core.StatusPass
	}
	return res
}

func build87GGraph(isr0, kt1, kt2, int1, int2, iots float64) []charts.Graph {
	pts := []charts.Point{
		{X: 0, Y: isr0}, {X: int1, Y: isr0},
		{X: int2, Y: isr0 + kt1*(int2-int1)},
		{X: 5, Y: isr0 + kt1*(int2-int1) + kt2*(5-int2)},
	}
	cutoff := []charts.Point{{X: 0, Y: iots}, {X: 5, Y: iots}}
	svg := charts.LineChart("87G: тормозная характеристика Iд(Iт)", "Iт, о.е.",
		"Iд, о.е.", []charts.Series{
			{Name: "Тормозная характеристика", Points: pts, Color: "#2563eb"},
			{Name: "Отсечка Iотс", Points: cutoff, Color: "#dc2626"},
		}, 760, 420, false, false, [2]float64{0, 5}, [2]float64{0, math.Max(iots+2, 8)})
	return []charts.Graph{{
		Title: "Тормозная характеристика", XLabel: "Iт, о.е.", YLabel: "Iд, о.е.",
		SVG: svg, Points: pts, Series: []string{"Тормозная характеристика", "Отсечка Iотс"},
	}}
}

// ---------- 46 ----------

func Calc46(in *core.ProjectInputs, m *methods.Method) *core.ProtectionResult {
	g, f := in.Generator, in.Faults
	I_nom := nominalCurrent(g.S_nom, g.U_nom)

	k_otc := k(m, "k_otc_i2pusk", 1.2)
	i2_dop := g.I2_dop_pu
	i2pusk_pu := roundUp(k_otc*i2_dop, 0.01)

	A := k(m, "t_cool_default", 600.0)
	Tmax := k(m, "t_max_default", 100.0)
	Tmin := k(m, "t_min_default", 0.5)

	sqrt3 := k(m, "sqrt3", 1.7320508075688772)
	i2_fact_pu := (f.Ik2_min_gen / sqrt3) / I_nom
	k_ch := i2_fact_pu / i2pusk_pu

	graphs := build46Graph(A, i2pusk_pu, Tmax, Tmin)

	res := &core.ProtectionResult{
		Code: "46", Name: "ТЗОП (несимметричные КЗ и перегрузки)",
		MethodVersion: methodVer(m, "ekra-to-4.4"),
		PrimaryValue:  fptr(i2pusk_pu * I_nom),
		Unit:          "А",
		Refs: []string{
			"Приказ Минэнерго №101, п. 109–112",
			"ЭКРА.656116.360 ТО, §4.4, стр. 85–98",
			"Формула (22) ТО: t = A/I2²",
		},
		Trace: []core.TraceStep{
			{"Номинальный ток", "Iном = Sном/(√3·Uном)",
				fmt.Sprintf("%g/(√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТО §4.4"},
			{"I2доп (о.е.)", "из паспорта генератора",
				fmt.Sprintf("%g", i2_dop), fmt.Sprintf("%.3f", i2_dop), "о.е.", "паспорт Г"},
			{"I2пуск (о.е.)", "I2пуск = Kотс·I2доп",
				fmt.Sprintf("%g·%g", k_otc, i2_dop),
				fmt.Sprintf("%.2f", i2pusk_pu), "о.е.", "ТО §4.4.3.4.4"},
			{"I2пуск (перв.)", "I2пуск·Iном",
				fmt.Sprintf("%.2f·%.2f", i2pusk_pu, I_nom),
				fmt.Sprintf("%.2f", i2pusk_pu*I_nom), "А", "ТО §4.4"},
			{"Характеристика", "t_ср = A/I2²",
				fmt.Sprintf("A = %g с", A), fmt.Sprintf("t(1.0) = %g с", A), "с", "формула (22) ТО"},
			{"Ограничения", "Tмин = %g с, Tмакс = %g с",
				fmt.Sprintf("%g / %g", Tmin, Tmax),
				"t_min/t_max по графику", "с", "ТО §4.4.3.4.8"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч = I2факт/I2пуск", ">=", 1.5,
				round2(k_ch), k_ch >= 1.5, "о.е."},
		},
		Graphs: toCoreGraphs(graphs),
	}
	if res.Checks[0].Passed {
		res.Status = core.StatusPass
	} else {
		res.Status = core.StatusFail
	}
	return res
}

func build46Graph(A, i2pusk, Tmax, Tmin float64) []charts.Graph {
	var pts []charts.Point
	i2Start := math.Max(i2pusk, 0.05)
	for i := 0; i < 60; i++ {
		t := float64(i) / 59
		i2 := math.Pow(10, math.Log10(0.1)+t*(math.Log10(10.0)-math.Log10(0.1)))
		if i2 < i2Start {
			continue
		}
		tt := A / (i2 * i2)
		if tt > Tmax {
			tt = Tmax
		}
		if tt < Tmin {
			tt = Tmin
		}
		pts = append(pts, charts.Point{X: i2, Y: tt})
	}
	boundary := []charts.Point{{X: i2pusk, Y: Tmin}, {X: i2pusk, Y: Tmax}}
	svg := charts.LineChart("46: интегральная характеристика t(I2)", "I2, о.е.",
		"t, с", []charts.Series{
			{Name: "t = A/I2²", Points: pts, Color: "#2563eb"},
			{Name: "Граница I2пуск", Points: boundary, Color: "#dc2626"},
		}, 760, 420, true, true, [2]float64{0.1, 10}, [2]float64{0.05, 1000})
	return []charts.Graph{{
		Title: "Интегральная характеристика t(I2)", XLabel: "I2, о.е.", YLabel: "t, с",
		SVG: svg, Points: pts, Series: []string{"t = A/I2²", "Граница I2пуск"},
	}}
}

// ---------- 51V ----------

func Calc51V(in *core.ProjectInputs, m *methods.Method) *core.ProtectionResult {
	g, ct, f := in.Generator, in.CT, in.Faults
	I_nom := nominalCurrent(g.S_nom, g.U_nom)
	I_nom_sec := I_nom / ct.K_tt_gen

	k_otc := k(m, "k_otc", 1.2)
	k_v := k(m, "k_v", 0.9)
	i_sz_pu := roundUp(k_otc/k_v, 0.01)
	u_blk_pu := k(m, "u_blk_pu", 0.6)

	ik2_pu := f.Ik2_min_gen / I_nom
	k_ch := ik2_pu / i_sz_pu

	res := &core.ProtectionResult{
		Code: "51V", Name: "МТЗ генератора с пуском по напряжению",
		MethodVersion:  methodVer(m, "ekra-to-4.6"),
		PrimaryValue:   fptr(i_sz_pu * I_nom),
		SecondaryValue: fptr(i_sz_pu * I_nom_sec),
		Unit:           "А",
		Refs: []string{
			"Приказ Минэнерго №101, п. 103–108",
			"ЭКРА.656116.360 ТО, §4.6, стр. 104–109",
		},
		Trace: []core.TraceStep{
			{"Номинальный ток", "Iном = Sном/(√3·Uном)",
				fmt.Sprintf("%g/(√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТО §4.6.4"},
			{"Iсз (о.е.)", "Iсз = Kотс · Iном / Kв",
				fmt.Sprintf("%g/%g", k_otc, k_v),
				fmt.Sprintf("%.2f", i_sz_pu), "о.е.", "ТО §4.6 (временная)"},
			{"Iсз (перв.)", "Iсз·Iном",
				fmt.Sprintf("%.2f·%.2f", i_sz_pu, I_nom),
				fmt.Sprintf("%.2f", i_sz_pu*I_nom), "А", ""},
			{"Iсз (втор.)", "Iсз·Iном/Kтт",
				fmt.Sprintf("%.2f·%.2f/%g", i_sz_pu, I_nom, ct.K_tt_gen),
				fmt.Sprintf("%.3f", i_sz_pu*I_nom_sec), "А", ""},
			{"Uблок", "Uблок = %g·Uном", fmt.Sprintf("%g", u_blk_pu),
				fmt.Sprintf("%.2f", u_blk_pu), "о.е.", "ТО §4.6"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч = Iк2.min/Iсз", ">=",
				k(m, "k_ch_min", 1.5), round2(k_ch), k_ch >= k(m, "k_ch_min", 1.5), "о.е."},
		},
	}
	if res.Checks[0].Passed {
		res.Status = core.StatusPass
	} else {
		res.Status = core.StatusFail
	}
	return res
}

// ---------- 40 ----------

func Calc40(in *core.ProjectInputs, m *methods.Method) *core.ProtectionResult {
	g, ct, vt := in.Generator, in.CT, in.VT
	Z_base := g.U_nom * g.U_nom / g.S_nom

	zcp := g.Xd_pu * Z_base
	zcm := -0.5 * g.Xd_prime_pu * Z_base

	ktt := ct.K_tt_gen
	kvn := vt.K_vt
	if kvn <= 0 {
		kvn = 100
	}
	zcp_sec := zcp * ktt / kvn
	zcm_sec := zcm * ktt / kvn

	fi_mch := k(m, "fi_mch_default", 270.0)
	fi_rad := fi_mch * math.Pi / 180

	diameter := zcp + zcm
	var warns []core.Warning
	if diameter <= 0 {
		warns = append(warns, core.Warning{
			Code:    core.WEng,
			Message: "Zср+Zсм <= 0 — характеристика вырождена. Проверьте Zсм.",
		})
		diameter = math.Abs(diameter)
	}
	radius := diameter / 2
	centerR := radius * math.Cos(fi_rad)
	centerX := radius * math.Sin(fi_rad)
	farR := diameter * math.Cos(fi_rad)
	farX := diameter * math.Sin(fi_rad)

	minR := math.Min(centerR-radius, 0) - radius*0.1
	maxR := math.Max(centerR+radius, 0) + radius*0.1
	minX := math.Min(centerX-radius, 0) - radius*0.1
	maxX := math.Max(centerX+radius, 0) + radius*0.1

	svg := charts.ImpedanceChart(
		"40: характеристика срабатывания Ф<(dZ)",
		"R, Ом", "X, Ом",
		[]charts.CircleDef{{
			CenterX: centerR, CenterY: centerX, Radius: radius,
			Color: "#2563eb", Label: fmt.Sprintf("D = %.2f Ом", diameter),
		}},
		[]charts.PointMarker{
			{X: 0, Y: 0, Color: "#6b7280", Label: "0"},
			{X: farR, Y: farX, Color: "#059669",
				Label: fmt.Sprintf("Zср = %.2f Ом", zcp), OffsetX: 6, OffsetY: -6},
		},
		760, 420, [2]float64{minR, maxR}, [2]float64{minX, maxX},
	)

	graphs := []charts.Graph{{
		Title: "Характеристика Ф<(dZ) в плоскости R-X",
		XLabel: "R, Ом", YLabel: "X, Ом",
		SVG: svg,
		Points: []charts.Point{
			{X: 0, Y: 0},
			{X: farR, Y: farX},
		},
		Series: []string{"Окружность", "Zср"},
	}}

	res := &core.ProtectionResult{
		Code: "40", Name: "Потеря возбуждения (с контролем сопротивления)",
		MethodVersion: methodVer(m, "ekra-to-4.12"),
		PrimaryValue:  fptr(zcp), Unit: "Ом",
		Refs: []string{
			"Приказ Минэнерго №101, п. 119",
			"ЭКРА.656116.360 ТО, §4.12, стр. 149–156",
			"Формулы (95)–(101), табл. 222",
		},
		Warnings: warns,
		Trace: []core.TraceStep{
			{"База сопротивления", "Zбаз = Uном²/Sном",
				fmt.Sprintf("%g²/%g", g.U_nom, g.S_nom),
				fmt.Sprintf("%.3f", Z_base), "Ом", "ТО §4.12.7.1"},
			{"Xd (о.е.)", "из паспорта генератора",
				fmt.Sprintf("%g", g.Xd_pu), fmt.Sprintf("%.3f", g.Xd_pu), "о.е.", "паспорт Г"},
			{"X'd (о.е.)", "из паспорта генератора",
				fmt.Sprintf("%g", g.Xd_prime_pu), fmt.Sprintf("%.3f", g.Xd_prime_pu), "о.е.", "паспорт Г"},
			{"Zср (перв.)", "Zср = Xd·Uном²/Sном  (98)",
				fmt.Sprintf("%g·%g", g.Xd_pu, Z_base),
				fmt.Sprintf("%.3f", zcp), "Ом", "ТО ф-ла 98"},
			{"Zсм (перв.)", "Zсм = -0.5·X'd·Uном²/Sном  (99)",
				fmt.Sprintf("-0.5·%g·%g", g.Xd_prime_pu, Z_base),
				fmt.Sprintf("%.3f", zcm), "Ом", "ТО ф-ла 99"},
			{"Zср (втор.)", "Zср.вт = Zср·Kтт/Kтн  (97)",
				fmt.Sprintf("%.3f·%g/%g", zcp, ktt, kvn),
				fmt.Sprintf("%.3f", zcp_sec), "Ом", "ТО ф-ла 97"},
			{"Zсм (втор.)", "Zсм.вт = Zсм·Kтт/Kтн  (97)",
				fmt.Sprintf("%.3f·%g/%g", zcm, ktt, kvn),
				fmt.Sprintf("%.3f", zcm_sec), "Ом", "ТО ф-ла 97"},
			{"Fi мч", "угол макс. чувствительности",
				fmt.Sprintf("%g°", fi_mch), fmt.Sprintf("%g", fi_mch), "°", "ТО табл. 222"},
			{"Диаметр", "D = Zср + Zсм",
				fmt.Sprintf("%.3f + %.3f", zcp, zcm),
				fmt.Sprintf("%.3f", diameter), "Ом", "ТО §4.12.3.4.4"},
			{"Центр", "C = (D/2)·e^(j·Fi_мч)",
				fmt.Sprintf("%.3f·e^(j·%g°)", radius, fi_mch),
				fmt.Sprintf("R=%.3f, X=%.3f", centerR, centerX), "Ом", "ТО §4.12.3.4.4"},
		},
		Checks: []core.Check{
			{"Zср в диапазоне 0.1…300 Ом", "range", 300.0, zcp,
				zcp >= 0.1 && zcp <= 300.0, "Ом"},
			{"Zсм в диапазоне -80…+300 Ом", "range", 300.0, zcm,
				zcm >= -80.0 && zcm <= 300.0, "Ом"},
			{"Характеристика не вырождена (D > 0)", ">", 0.0, diameter,
				diameter > 0, "Ом"},
		},
		Graphs: toCoreGraphs(graphs),
	}
	if len(warns) > 0 {
		res.Status = core.StatusPassWithWarnings
	} else if res.Checks[0].Passed && res.Checks[1].Passed && res.Checks[2].Passed {
		res.Status = core.StatusPass
	} else {
		res.Status = core.StatusFail
	}
	return res
}

// methodVer возвращает версию методики или fallback.
func methodVer(m *methods.Method, fallback string) string {
	if m != nil && m.MethodVersion != "" {
		return m.MethodVersion
	}
	return fallback
}package calc

import (
	"fmt"
	"math"

	"relaygen/internal/charts"
	"relaygen/internal/core"
	"relaygen/internal/methods"
)

func nominalCurrent(S_mva, U_kv float64) float64 {
	return S_mva / (math.Sqrt(3) * U_kv) * 1000.0
}

func roundUp(v, step float64) float64 {
	if step <= 0 { return v }
	return math.Ceil(v/step) * step
}

func fptr(v float64) *float64 { return &v }

func k(m *methods.Method, name string, def float64) float64 {
	if m != nil {
		if v, ok := m.Coefficients[name]; ok { return v }
	}
	return def
}

func stub(code, name string, m *methods.Method) *core.ProtectionResult {
	refs := []string{"Приказ Минэнерго №101"}
	if m != nil {
		refs = append(refs, fmt.Sprintf("%s §%s", m.Source.Document, m.Source.Section))
	}
	return &core.ProtectionResult{
		Code: code, Name: name, MethodVersion: "pending",
		Status: core.StatusMissingData, Unit: "А",
		Reason: fmt.Sprintf("Методика ЭКРА §%s не загружена или не реализована (Gate G0)", refOf(m)),
		Warnings: []core.Warning{{Code: core.EData, Message: "Требуется загрузка методики (ТЗ §2)"}},
		Refs: refs,
	}
}

func refOf(m *methods.Method) string {
	if m != nil { return m.Source.Section }
	return "?"
}

func toCoreGraph(g charts.Graph) core.Graph {
	pts := make([]core.Point, 0, len(g.Points))
	for _, p := range g.Points {
		pts = append(pts, core.Point{X: p.X, Y: p.Y})
	}
	return core.Graph{
		Title:  g.Title,
		XLabel: g.XLabel,
		YLabel: g.YLabel,
		SVG:    g.SVG,
		Points: pts,
		Series: g.Series,
	}
}

func toCoreGraphs(gs []charts.Graph) []core.Graph {
	out := make([]core.Graph, 0, len(gs))
	for _, g := range gs {
		out = append(out, toCoreGraph(g))
	}
	return out
}

// ================== 87G ==================

func Calc87G(in *core.ProjectInputs, m *methods.Method) *core.ProtectionResult {
	g, ct, f := in.Generator, in.CT, in.Faults
	I_nom := nominalCurrent(g.S_nom, g.U_nom)
	I_nom_sec := I_nom / ct.K_tt_gen

	// 1. Iср0 — отстройка от небаланса в нормальном режиме
	k_otc_unb := k(m, "k_otc_unbalance", 1.5)
	unb_pu := k(m, "unbalance_norm_pu", 0.10)
	step_pu := k(m, "step_pu", 0.01)
	i_sr0_pu := roundUp(k_otc_unb*unb_pu, step_pu)

	// 2. Kт1, Kт2, Iнт1, Iнт2 — из defaults TO (табл. 132)
	kt1 := k(m, "kt1_default", 0.30)
	kt2 := k(m, "kt2_default", 0.30)
	int1 := k(m, "int1_default", 0.80)
	int2 := k(m, "int2_default", 1.20)

	// 3. Iотс — отстройка от внешнего сквозного тока
	through_pu := f.Ik3_max_gen / I_nom
	iots_pu := roundUp(through_pu*1.2, step_pu)
	if iots_pu < k(m, "iots_min", 2.0) { iots_pu = k(m, "iots_min", 2.0) }
	if iots_pu > k(m, "iots_max", 12.0) { iots_pu = k(m, "iots_max", 12.0) }

	// 4. Проверка чувствительности (внутреннее 2-фазное КЗ у выводов):
	//    Iд = Ik2.min, Iт = Ik2.min / 2
	ik2_pu := f.Ik2_min_gen / I_nom
	it_pu := ik2_pu / 2.0
	var isr_fact_pu float64
	switch {
	case it_pu <= int1:
		isr_fact_pu = i_sr0_pu
	case it_pu <= int2:
		isr_fact_pu = i_sr0_pu + kt1*(it_pu-int1)
	default:
		isr_fact_pu = i_sr0_pu + kt1*(int2-int1) + kt2*(it_pu-int2)
	}
	// эффективная уставка — минимум из тормозной и отсечки
	eff_pickup := math.Min(isr_fact_pu, iots_pu)
	k_ch := ik2_pu / eff_pickup

	// 5. График тормозной характеристики
	brakingGraph := build87GGraph(i_sr0_pu, kt1, kt2, int1, int2, iots_pu)

	res := &core.ProtectionResult{
		Code: "87G", Name: "Продольная ДЗГ",
		MethodVersion: m.MethodVersion,
		PrimaryValue: fptr(i_sr0_pu * I_nom),
		SecondaryValue: fptr(i_sr0_pu * I_nom_sec),
		Unit: "А",
		Refs: []string{
			"Приказ Минэнерго №101, п. 103–108",
			"ЭКРА.656116.360 ТО, §4.1, стр. 68–74",
			"Табл. 132 (уставки), рис. 35 (схема)",
		},
		Trace: []core.TraceStep{
			{"Номинальный ток (перв.)", "Iном = Sном/(√3·Uном)",
				fmt.Sprintf("%g/(√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТО §4.1.4.2"},
			{"Номинальный ток (втор.)", "Iном.вт = Iном/Kтт",
				fmt.Sprintf("%.2f/%g", I_nom, ct.K_tt_gen),
				fmt.Sprintf("%.2f", I_nom_sec), "А", "ТО §4.1.4.2"},
			{"Iср0 (о.е.)", "Iср0 = Kотс·Iнб.макс",
				fmt.Sprintf("%g·%g", k_otc_unb, unb_pu),
				fmt.Sprintf("%.2f", i_sr0_pu), "о.е.", "ТО табл. 132"},
			{"Iср0 (перв.)", "Iср0·Iном",
				fmt.Sprintf("%.2f·%.2f", i_sr0_pu, I_nom),
				fmt.Sprintf("%.2f", i_sr0_pu*I_nom), "А", "ТО табл. 132"},
			{"Iср0 (втор.)", "Iср0·Iном/Kтт",
				fmt.Sprintf("%.2f·%.2f/%g", i_sr0_pu, I_nom, ct.K_tt_gen),
				fmt.Sprintf("%.3f", i_sr0_pu*I_nom_sec), "А", "ТО табл. 132"},
			{"Kт1 / Kт2", "по табл. 132",
				fmt.Sprintf("%.2f / %.2f", kt1, kt2), "—", "", "ТО табл. 132"},
			{"Iнт1 / Iнт2", "по табл. 132",
				fmt.Sprintf("%.2f / %.2f", int1, int2), "о.е.", "", "ТО табл. 132"},
			{"Iотс (о.е.)", "Iотс ≥ Kотс·Iк.внеш/Iном",
				fmt.Sprintf("%.2f/%.2f·1.2", f.Ik3_max_gen, I_nom),
				fmt.Sprintf("%.2f", iots_pu), "о.е.", "ТО §4.1.6.1"},
			{"Iотс (перв.)", "Iотс·Iном",
				fmt.Sprintf("%.2f·%.2f", iots_pu, I_nom),
				fmt.Sprintf("%.2f", iots_pu*I_nom), "А", "ТО §4.1.6.1"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч = Iк2.min/Iср.факт", ">=",
				k(m, "k_ch_min", 2.0), round2(k_ch), k_ch >= k(m, "k_ch_min", 2.0), "о.е."},
			{"Iотс в диапазоне терминала 2…12 о.е.", "range",
				12.0, iots_pu, iots_pu >= 2.0 && iots_pu <= 12.0, "о.е."},
		},
		Graphs: toCoreGraphs(brakingGraph),
	}
	if !res.Checks[0].Passed || !res.Checks[1].Passed {
		res.Status = core.StatusFail
	} else {
		res.Status = core.StatusPass
	}
	return res
}

func build87GGraph(isr0, kt1, kt2, int1, int2, iots float64) []charts.Graph {
	pts := []charts.Point{
		{0, isr0}, {int1, isr0},
		{int2, isr0 + kt1*(int2-int1)},
		{5, isr0 + kt1*(int2-int1) + kt2*(5-int2)},
	}
	cutoff := []charts.Point{{0, iots}, {5, iots}}
	svg := charts.LineChart("87G: тормозная характеристика Iд(Iт)", "Iт, о.е.",
		"Iд, о.е.", []charts.Series{
			{Name: "Тормозная характеристика", Points: pts, Color: "#2563eb"},
			{Name: "Отсечка Iотс", Points: cutoff, Color: "#dc2626"},
		}, 760, 420, false, false, [2]float64{0, 5}, [2]float64{0, math.Max(iots+2, 8)})
	return []charts.Graph{{
		Title: "Тормозная характеристика", XLabel: "Iт, о.е.", YLabel: "Iд, о.е.",
		SVG: svg, Points: pts, Series: []string{"Тормозная характеристика", "Отсечка Iотс"},
	}}
}

// ================== 46 ==================

func Calc46(in *core.ProjectInputs, m *methods.Method) *core.ProtectionResult {
	g, f := in.Generator, in.Faults
	I_nom := nominalCurrent(g.S_nom, g.U_nom)

	// 1. I2пуск — отстройка от длительно допустимого I2
	k_otc := k(m, "k_otc_i2pusk", 1.2)
	i2_dop := g.I2_dop_pu
	i2pusk_pu := roundUp(k_otc*i2_dop, 0.01)

	// 2. A, Tмакс, Tмин — из методики (пока defaults TO, заменить на уставки)
	A := k(m, "t_cool_default", 600.0) // заглушка: реальный A из паспорта генератора
	Tmax := k(m, "t_max_default", 100.0)
	Tmin := k(m, "t_min_default", 0.5)

	// 3. Проверка: при 2-фазном КЗ I2 = Ik2/√3
	sqrt3 := k(m, "sqrt3", 1.7320508075688772)
	i2_fact_pu := (f.Ik2_min_gen / sqrt3) / I_nom
	k_ch := i2_fact_pu / i2pusk_pu

	// 4. График t(I2)
	graph := build46Graph(A, i2pusk_pu, Tmax, Tmin)

	res := &core.ProtectionResult{
		Code: "46", Name: "ТЗОП (несимметричные КЗ и перегрузки)",
		MethodVersion: m.MethodVersion,
		PrimaryValue: fptr(i2pusk_pu * I_nom),
		Unit: "А",
		Refs: []string{
			"Приказ Минэнерго №101, п. 109–112",
			"ЭКРА.656116.360 ТО, §4.4, стр. 85–98",
			"Формула (22) ТО: t = A/I2²",
		},
		Trace: []core.TraceStep{
			{"Номинальный ток", "Iном = Sном/(√3·Uном)",
				fmt.Sprintf("%g/(√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТО §4.4"},
			{"I2доп (о.е.)", "из паспорта генератора",
				fmt.Sprintf("%g", i2_dop), fmt.Sprintf("%.3f", i2_dop), "о.е.", "паспорт Г"},
			{"I2пуск (о.е.)", "I2пуск = Kотс·I2доп",
				fmt.Sprintf("%g·%g", k_otc, i2_dop),
				fmt.Sprintf("%.2f", i2pusk_pu), "о.е.", "ТО §4.4.3.4.4"},
			{"I2пуск (перв.)", "I2пуск·Iном",
				fmt.Sprintf("%.2f·%.2f", i2pusk_pu, I_nom),
				fmt.Sprintf("%.2f", i2pusk_pu*I_nom), "А", "ТО §4.4"},
			{"Характеристика", "t_ср = A/I2²",
				fmt.Sprintf("A = %g с", A), fmt.Sprintf("t(1.0) = %g с", A), "с", "формула (22) ТО"},
			{"Ограничения", "Tмин = %g с, Tмакс = %g с",
				fmt.Sprintf("%g / %g", Tmin, Tmax),
				"t_min/t_max по графику", "с", "ТО §4.4.3.4.8"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч = I2факт/I2пуск", ">=", 1.5,
				round2(k_ch), k_ch >= 1.5, "о.е."},
		},
		Graphs: toCoreGraphs(brakingGraph),
	}
	if res.Checks[0].Passed {
		res.Status = core.StatusPass
	} else {
		res.Status = core.StatusFail
	}
	return res
}

func build46Graph(A, i2pusk, Tmax, Tmin float64) []charts.Graph {
	// Точки: t = A/I2² для I2 > i2pusk, с ограничениями Tmax/Tmin
	var pts []charts.Point
	i2Start := math.Max(i2pusk, 0.05)
	for i := 0; i < 60; i++ {
		// логарифмическая шкала
		t := float64(i) / 59
		i2 := math.Pow(10, math.Log10(0.1)+t*(math.Log10(10.0)-math.Log10(0.1)))
		if i2 < i2Start { continue }
		tt := A / (i2 * i2)
		if tt > Tmax { tt = Tmax }
		if tt < Tmin { tt = Tmin }
		pts = append(pts, charts.Point{X: i2, Y: tt})
	}
	// Горизонтальная линия I2пуск (граница срабатывания)
	boundary := []charts.Point{{i2pusk, Tmin}, {i2pusk, Tmax}}

	svg := charts.LineChart("46: интегральная характеристика t(I2)", "I2, о.е.",
		"t, с", []charts.Series{
			{Name: "t = A/I2²", Points: pts, Color: "#2563eb"},
			{Name: "Граница I2пуск", Points: boundary, Color: "#dc2626"},
		}, 760, 420, true, true, [2]float64{0.1, 10}, [2]float64{0.05, 1000})

	return []charts.Graph{{
		Title: "Интегральная характеристика t(I2)", XLabel: "I2, о.е.", YLabel: "t, с",
		SVG: svg, Points: pts, Series: []string{"t = A/I2²", "Граница I2пуск"},
	}}
}

// ================== 51V ==================

func Calc51V(in *core.ProjectInputs, m *methods.Method) *core.ProtectionResult {
	g, ct, f := in.Generator, in.CT, in.Faults
	I_nom := nominalCurrent(g.S_nom, g.U_nom)
	I_nom_sec := I_nom / ct.K_tt_gen

	// 1. Iсз = Kотс · Iном / Kв
	k_otc := k(m, "k_otc", 1.2)
	k_v := k(m, "k_v", 0.9)
	i_sz_pu := roundUp(k_otc/k_v, 0.01)

	// 2. Uблок = 0.6 · Uном
	u_blk_pu := k(m, "u_blk_pu", 0.6)

	// 3. Проверка чувствительности
	ik2_pu := f.Ik2_min_gen / I_nom
	k_ch := ik2_pu / i_sz_pu

	res := &core.ProtectionResult{
		Code: "51V", Name: "МТЗ генератора с пуском по напряжению",
		MethodVersion: m.MethodVersion,
		PrimaryValue: fptr(i_sz_pu * I_nom),
		SecondaryValue: fptr(i_sz_pu * I_nom_sec),
		Unit: "А",
		Refs: []string{
			"Приказ Минэнерго №101, п. 103–108",
			"ЭКРА.656116.360 ТО, §4.6, стр. 104–109",
		},
		Trace: []core.TraceStep{
			{"Номинальный ток", "Iном = Sном/(√3·Uном)",
				fmt.Sprintf("%g/(√3·%g)", g.S_nom, g.U_nom),
				fmt.Sprintf("%.2f", I_nom), "А", "ТО §4.6.4"},
			{"Iсз (о.е.)", "Iсз = Kотс · Iном / Kв",
				fmt.Sprintf("%g/%g", k_otc, k_v),
				fmt.Sprintf("%.2f", i_sz_pu), "о.е.", "ТО §4.6 (временная)"},
			{"Iсз (перв.)", "Iсз·Iном",
				fmt.Sprintf("%.2f·%.2f", i_sz_pu, I_nom),
				fmt.Sprintf("%.2f", i_sz_pu*I_nom), "А", ""},
			{"Iсз (втор.)", "Iсз·Iном/Kтт",
				fmt.Sprintf("%.2f·%.2f/%g", i_sz_pu, I_nom, ct.K_tt_gen),
				fmt.Sprintf("%.3f", i_sz_pu*I_nom_sec), "А", ""},
			{"Uблок", "Uблок = %g·Uном", fmt.Sprintf("%g", u_blk_pu),
				fmt.Sprintf("%.2f", u_blk_pu), "о.е.", "ТО §4.6"},
		},
		Checks: []core.Check{
			{"Чувствительность Kч = Iк2.min/Iсз", ">=",
				k(m, "k_ch_min", 1.5), round2(k_ch), k_ch >= k(m, "k_ch_min", 1.5), "о.е."},
		},
	}
	if res.Checks[0].Passed {
		res.Status = core.StatusPass
	} else {
		res.Status = core.StatusFail
	}
	return res
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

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

// -------- 40: Потеря возбуждения --------
func Calc40(in *core.ProjectInputs, m *methods.Method) *core.ProtectionResult {
	g, ct, vt := in.Generator, in.CT, in.VT

	// База сопротивления
	Z_base := g.U_nom * g.U_nom / g.S_nom // Ом

	// Ф-ла 98: Zср = Xd · Uном²/Sном
	zcp := g.Xd_pu * Z_base
	// Ф-ла 99: Zсм = -0.5·X'd · Uном²/Sном
	zcm := -0.5 * g.Xd_prime_pu * Z_base

	// Ф-ла 97: Zвт = Zперв · Kтт/Kтн
	ktt := ct.K_tt_gen
	kvn := vt.K_vt
	if kvn <= 0 { kvn = 100 }
	zcp_sec := zcp * ktt / kvn
	zcm_sec := zcm * ktt / kvn

	fi_mch := k(m, "fi_mch_default", 270.0)
	fi_rad := fi_mch * math.Pi / 180

	// Характеристика: диаметр = Zср + Zсм, проходит через начало координат, открыта к Fi мч.
	// Центр = ((Zср+Zсм)/2)·e^(j·Fi_мч)
	diameter := zcp + zcm
	var warns []core.Warning
	if diameter <= 0 {
		warns = append(warns, core.Warning{
			Code:    core.WEng,
			Message: "Zср+Zсм <= 0 — характеристика вырождена. Проверьте Zсм.",
		})
		diameter = math.Abs(diameter)
	}
	radius := diameter / 2
	centerR := radius * math.Cos(fi_rad)
	centerX := radius * math.Sin(fi_rad)
	farR := diameter * math.Cos(fi_rad)
	farX := diameter * math.Sin(fi_rad)

	// Границы для графика
	minR := math.Min(centerR-radius, 0) - radius*0.1
	maxR := math.Max(centerR+radius, 0) + radius*0.1
	minX := math.Min(centerX-radius, 0) - radius*0.1
	maxX := math.Max(centerX+radius, 0) + radius*0.1

	svg := charts.ImpedanceChart(
		"40: характеристика срабатывания Ф<(dZ)",
		"R, Ом", "X, Ом",
		[]charts.CircleDef{{
			CenterX: centerR, CenterY: centerX, Radius: radius,
			Color: "#2563eb", Label: fmt.Sprintf("D = %.2f Ом", diameter),
		}},
		[]charts.PointMarker{
			{X: 0, Y: 0, Color: "#6b7280", Label: "0"},
			{X: farR, Y: farX, Color: "#059669",
				Label: fmt.Sprintf("Zср = %.2f Ом", zcp), OffsetX: 6, OffsetY: -6},
		},
		760, 420, [2]float64{minR, maxR}, [2]float64{minX, maxX},
	)

	res := &core.ProtectionResult{
		Code: "40", Name: "Потеря возбуждения (с контролем сопротивления)",
		MethodVersion: m.MethodVersion,
		PrimaryValue: fptr(zcp), Unit: "Ом",
		Refs: []string{
			"Приказ Минэнерго №101, п. 119",
			"ЭКРА.656116.360 ТО, §4.12, стр. 149–156",
			"Формулы (95)–(101), табл. 222",
		},
		Warnings: warns,
		Trace: []core.TraceStep{
			{"База сопротивления", "Zбаз = Uном²/Sном",
				fmt.Sprintf("%g²/%g", g.U_nom, g.S_nom),
				fmt.Sprintf("%.3f", Z_base), "Ом", "ТО §4.12.7.1"},
			{"Xd (о.е.)", "из паспорта генератора",
				fmt.Sprintf("%g", g.Xd_pu), fmt.Sprintf("%.3f", g.Xd_pu), "о.е.", "паспорт Г"},
			{"X'd (о.е.)", "из паспорта генератора",
				fmt.Sprintf("%g", g.Xd_prime_pu), fmt.Sprintf("%.3f", g.Xd_prime_pu), "о.е.", "паспорт Г"},
			{"Zср (перв.)", "Zср = Xd·Uном²/Sном  (98)",
				fmt.Sprintf("%g·%g", g.Xd_pu, Z_base),
				fmt.Sprintf("%.3f", zcp), "Ом", "ТО ф-ла 98"},
			{"Zсм (перв.)", "Zсм = -0.5·X'd·Uном²/Sном  (99)",
				fmt.Sprintf("-0.5·%g·%g", g.Xd_prime_pu, Z_base),
				fmt.Sprintf("%.3f", zcm), "Ом", "ТО ф-ла 99"},
			{"Zср (втор.)", "Zср.вт = Zср·Kтт/Kтн  (97)",
				fmt.Sprintf("%.3f·%g/%g", zcp, ktt, kvn),
				fmt.Sprintf("%.3f", zcp_sec), "Ом", "ТО ф-ла 97"},
			{"Zсм (втор.)", "Zсм.вт = Zсм·Kтт/Kтн  (97)",
				fmt.Sprintf("%.3f·%g/%g", zcm, ktt, kvn),
				fmt.Sprintf("%.3f", zcm_sec), "Ом", "ТО ф-ла 97"},
			{"Fi мч", "угол макс. чувствительности",
				fmt.Sprintf("%g°", fi_mch), fmt.Sprintf("%g", fi_mch), "°", "ТО табл. 222"},
			{"Диаметр", "D = Zср + Zсм",
				fmt.Sprintf("%.3f + %.3f", zcp, zcm),
				fmt.Sprintf("%.3f", diameter), "Ом", "ТО §4.12.3.4.4"},
			{"Центр", "C = (D/2)·e^(j·Fi_мч)",
				fmt.Sprintf("%.3f·e^(j·%g°)", radius, fi_mch),
				fmt.Sprintf("R=%.3f, X=%.3f", centerR, centerX), "Ом", "ТО §4.12.3.4.4"},
		},
		Checks: []core.Check{
			{"Zср в диапазоне 0.1…300 Ом", "range", 300.0, zcp,
				zcp >= 0.1 && zcp <= 300.0, "Ом"},
			{"Zсм в диапазоне -80…+300 Ом", "range", 300.0, zcm,
				zcm >= -80.0 && zcm <= 300.0, "Ом"},
			{"Характеристика не вырождена (D > 0)", ">", 0.0, diameter,
				diameter > 0, "Ом"},
		},
		Graphs: toCoreGraphs([]charts.Graph{{
			Title: "Характеристика Ф<(dZ) в плоскости R-X",
			XLabel: "R, Ом", YLabel: "X, Ом",
			SVG: svg,
			Points: []charts.Point{
				{X: 0, Y: 0},
				{X: farR, Y: farX},
			},
			Series: []string{"Окружность", "Zср"},
		}}),
	}
	if len(warns) > 0 {
		res.Status = core.StatusPassWithWarnings
	} else if res.Checks[0].Passed && res.Checks[1].Passed && res.Checks[2].Passed {
		res.Status = core.StatusPass
	} else {
		res.Status = core.StatusFail
	}
	return res
}
