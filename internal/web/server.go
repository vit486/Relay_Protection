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
"relaygen/internal/methods"

type Server struct {
	dataDir  string
	mux      *http.ServeMux
	idxTmpl  *template.Template
	resTmpl  *template.Template
	registry []core.Protection
	// methods — карта код -> Method, загруженная из methods/*.json
	methods  map[string]*methods.Method
}

func NewServer(dataDir string) (*Server, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil { return nil, err }

	// Методики
	mtds, err := methods.LoadDir("./methods")
	if err != nil { return nil, err }
	if len(mtds) == 0 {
		log.Println("methods/*.json не найдены — работаю на встроенных defaults")
	}

	// Каталог защит из ТО ЭКРА.656116.360 (ред. 11.2023, изм.8)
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

		// ===== Заглушки (загрузить методику из ТО) =====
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
		{Code: "40", Name: "Потеря возбуждения", MethodVersion: "pending",
		 PUE: "п. 119", Applies: core.Always,
		 Calc: func(in *core.ProjectInputs) *core.ProtectionResult {
			 return calc.Stub("40", "Потеря возбуждения", mtds["40"])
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

	s := &Server{dataDir: dataDir, mux: http.NewServeMux(),
		idxTmpl: idx, resTmpl: res, registry: registry, methods: mtds}
	// маршруты как раньше
	return s, nil
}
