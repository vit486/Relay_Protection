package core

type Protection struct {
	Code          string
	Name          string
	MethodVersion string
	PUE           string   // ссылка на пункт Приказа №101
	Order101      bool
	Requires      []string // имена полей ProjectInputs
	Applies       func(*ProjectInputs) (bool, string)
	Calc          func(*ProjectInputs) *ProtectionResult
}

var Registry []Protection

func Register(p Protection) {
	Registry = append(Registry, p)
}

func Always(_ *ProjectInputs) (bool, string) { return true, "" }

func OnlyBlock(in *ProjectInputs) (bool, string) {
	if in.Connection == "block" {
		return true, ""
	}
	return false, "Только для блока генератор–трансформатор"
}

func NeedBranches(in *ProjectInputs) (bool, string) {
	if in.Generator.Branches >= 2 {
		return true, ""
	}
	return false, "Требуются параллельные ветви обмотки статора"
}
