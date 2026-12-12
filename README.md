relaygen/
├── go.mod
├── cmd/relaygen/main.go
├── internal/core/models.go
├── internal/core/registry.go
├── internal/calc/calc.go
├── internal/snapshot/snapshot.go
├── internal/report/docx.go
├── internal/web/server.go
├── internal/web/templates/index.html
├── internal/web/templates/result.html
├── internal/web/static/style.css
└── README.md

# RelayGen — расчёт уставок РЗА блока генератор–трансформатор

Демо-сборка 0.1.0. Реализует WP-02, WP-05…09 (частично), WP-14 в сжатом виде.

## Требования

- Go 1.23 или новее
- ОС: Windows, Linux, macOS

## Быстрый старт

```bash
cd relaygen
go run ./cmd/relaygen
