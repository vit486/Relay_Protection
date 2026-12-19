package charts

import (
	"fmt"
	"math"
	"strings"
)

type Point struct{ X, Y float64 }
type Series struct {
	Name   string
	Points []Point
	Color  string
}

type Graph struct {
	Title  string
	XLabel string
	YLabel string
	SVG    string
	Points []Point // таблица контрольных точек (ТЗ §11)
	Series []string
}

func LineChart(title, xLabel, yLabel string, series []Series,
	w, h int, logX, logY bool, xR, yR [2]float64) string {

	if w <= 0 { w = 760 }
	if h <= 0 { h = 420 }
	const padL, padR, padT, padB = 72, 24, 46, 58
	plotW := float64(w - padL - padR)
	plotH := float64(h - padT - padB)

	mapX := func(x float64) float64 {
		if logX {
			return float64(padL) + (math.Log10(x)-math.Log10(xR[0]))/
				(math.Log10(xR[1])-math.Log10(xR[0]))*plotW
		}
		return float64(padL) + (x-xR[0])/(xR[1]-xR[0])*plotW
	}
	mapY := func(y float64) float64 {
		if logY {
			return float64(padT) + plotH - (math.Log10(y)-math.Log10(yR[0]))/
				(math.Log10(yR[1])-math.Log10(yR[0]))*plotH
		}
		return float64(padT) + plotH - (y-yR[0])/(yR[1]-yR[0])*plotH
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" font-family="sans-serif" font-size="12">`, w, h, w, h)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	fmt.Fprintf(&b, `<text x="%d" y="24" text-anchor="middle" font-size="14" font-weight="600">%s</text>`, w/2, esc(title))

	// сетка
	for i := 0; i <= 6; i++ {
		t := float64(i) / 6
		var xv float64
		if logX { xv = math.Pow(10, math.Log10(xR[0])+t*(math.Log10(xR[1])-math.Log10(xR[0]))) } else { xv = xR[0] + t*(xR[1]-xR[0]) }
		x := mapX(xv)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="#e5e7eb"/>`, x, padT, x, padT+int(plotH))
		fmt.Fprintf(&b, `<text x="%.1f" y="%d" text-anchor="middle" fill="#6b7280">%.3g</text>`, x, padT+int(plotH)+18, xv)
	}
	for i := 0; i <= 5; i++ {
		t := float64(i) / 5
		var yv float64
		if logY { yv = math.Pow(10, math.Log10(yR[0])+t*(math.Log10(yR[1])-math.Log10(yR[0]))) } else { yv = yR[0] + t*(yR[1]-yR[0]) }
		y := mapY(yv)
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="#e5e7eb"/>`, padL, y, padL+int(plotW), y)
		fmt.Fprintf(&b, `<text x="%d" y="%.1f" text-anchor="end" fill="#6b7280">%.3g</text>`, padL-6, y+4, yv)
	}

	fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" fill="#374151">%s</text>`, padL+int(plotW/2), h-16, esc(xLabel))
	fmt.Fprintf(&b, `<text transform="translate(18,%d) rotate(-90)" text-anchor="middle" fill="#374151">%s</text>`, padT+int(plotH/2), esc(yLabel))

	// серии
	for si, s := range series {
		color := s.Color
		if color == "" {
			color = []string{"#2563eb", "#dc2626", "#059669", "#d97706", "#7c3aed"}[si%5]
		}
		pts := make([]string, 0, len(s.Points))
		for _, p := range s.Points {
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", mapX(p.X), mapY(p.Y)))
		}
		fmt.Fprintf(&b, `<polyline fill="none" stroke="%s" stroke-width="2.2" points="%s"/>`, color, strings.Join(pts, " "))
	}

	// легенда
	lx, ly := padL+10, padT+16
	for si, s := range series {
		color := s.Color
		if color == "" {
			color = []string{"#2563eb", "#dc2626", "#059669", "#d97706", "#7c3aed"}[si%5]
		}
		fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="3"/>`, lx, ly+si*18, lx+18, ly+si*18, color)
		fmt.Fprintf(&b, `<text x="%d" y="%d" fill="#374151">%s</text>`, lx+24, ly+si*18+4, esc(s.Name))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
