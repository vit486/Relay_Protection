package report

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"

	"relaygen/internal/snapshot"
)

const contentTypesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`

const relsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`

const docRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`

func BuildDOCX(snap *snapshot.Snapshot) ([]byte, error) {
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)

	files := map[string]string{
		"[Content_Types].xml":        contentTypesXML,
		"_rels/.rels":                relsXML,
		"word/_rels/document.xml.rels": docRelsXML,
		"word/document.xml":          buildDocumentXML(snap),
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil { return nil, err }
		if _, err := w.Write([]byte(content)); err != nil { return nil, err }
	}
	if err := zw.Close(); err != nil { return nil, err }
	return buf.Bytes(), nil
}

func buildDocumentXML(snap *snapshot.Snapshot) string {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)

	add := func(text string, bold bool) {
		b.WriteString(`<w:p><w:r><w:rPr>`)
		if bold { b.WriteString(`<w:b/>`) }
		b.WriteString(`</w:rPr><w:t xml:space="preserve">`)
		b.WriteString(html.EscapeString(text))
		b.WriteString(`</w:t></w:r></w:p>`)
	}

	add("Расчёт уставок РЗА блока генератор–трансформатор", true)
	add(fmt.Sprintf("Проект: %s", snap.Inputs.ProjectName), false)
	add(fmt.Sprintf("Разработал: %s   Проверил: %s", snap.Inputs.Developer, snap.Inputs.Checker), false)
	add(fmt.Sprintf("Дата: %s   SHA-256 снимка: %s", snap.Meta.CreatedAt.Format("2006-01-02 15:04:05 UTC"), snap.SHA256), false)
	if !snap.Meta.GateG0Signed {
		add("*** ПРЕДВАРИТЕЛЬНЫЙ ОТЧЁТ. Gate G0 не подписан. ***", true)
	}
	add(fmt.Sprintf("Версия программы: %s   Версия методики: %s", snap.Meta.AppVersion, snap.Meta.MethodVersion), false)

	add("Сводная таблица уставок", true)
	for _, r := range snap.Results {
		line := fmt.Sprintf("%s — %s | статус: %s", r.Code, r.Name, r.Status)
		if r.PrimaryValue != nil {
			line += fmt.Sprintf(" | Iперв = %.3f %s", *r.PrimaryValue, r.Unit)
		}
		if r.SecondaryValue != nil {
			line += fmt.Sprintf(" | Iвтор = %.3f", *r.SecondaryValue)
		}
		add(line, false)
	}

	for _, r := range snap.Results {
		add(fmt.Sprintf("%s — %s", r.Code, r.Name), true)
		add(fmt.Sprintf("Статус: %s", r.Status), false)
		if r.Reason != "" {
			add(fmt.Sprintf("Причина: %s", r.Reason), false)
		}
		if len(r.Warnings) > 0 {
			add("Предупреждения:", false)
			for _, w := range r.Warnings {
				add(fmt.Sprintf("  [%s] %s", w.Code, w.Message), false)
			}
		}
		if len(r.Trace) > 0 {
			add("Трассировка расчёта:", false)
			for _, t := range r.Trace {
				add(fmt.Sprintf("  %s: %s = %s = %s %s  [%s]",
					t.Label, t.Formula, t.Substitution, t.Result, t.Unit, t.Ref), false)
			}
		}
		if len(r.Checks) > 0 {
			add("Проверки:", false)
			for _, c := range r.Checks {
				status := "OK"
				if !c.Passed { status = "FAIL" }
				add(fmt.Sprintf("  %s: факт %.3f %s %s %.3f → %s",
					c.Name, c.Actual, c.Condition, status, c.Threshold, status), false)
			}
		}
		if len(r.Refs) > 0 {
			add("Ссылки:", false)
			for _, ref := range r.Refs {
				add("  "+ref, false)
			}
		}
	}

	add("Подпись разработчика: ______________", false)
	add("Подпись проверяющего: ______________", false)

	b.WriteString(`</w:body></w:document>`)
	return b.String()
}
