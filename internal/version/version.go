// Package version предоставляет информацию о версии сборки.
//
// Версия приложения читается из файла VERSION через go:embed на этапе
// компиляции (см. гайд VERSIONING). Метаданные сборки (git-коммит, время
// сборки, версия Go) внедряются через -ldflags -X при сборке в Makefile;
// без них — значения по умолчанию "unknown".
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var versionFile string

var (
	// Version — из файла VERSION, встраивается при компиляции.
	Version = parseVersion(versionFile)

	GitCommit = "unknown" // переопределяется ldflags
	BuildTime = "unknown" // UTC RFC3339, переопределяется ldflags
	GoVersion = "unknown" // версия инструментария, переопределяется ldflags
)

// parseVersion: TrimSpace; пустое значение → fallback "dev".
func parseVersion(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return "dev"
	}
	return s
}

// Геттеры (инкапсуляция, точка расширения):

func GetVersion() string   { return Version }
func GetGitCommit() string { return GitCommit }
func GetBuildTime() string { return BuildTime }
func GetGoVersion() string { return GoVersion }
