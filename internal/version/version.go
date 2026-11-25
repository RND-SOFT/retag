// Package version предоставляет информацию о версии сборки.
//
// Версия приложения читается из файла VERSION через go:embed на этапе
// компиляции (см. гайд VERSIONING). Метаданные сборки (git-коммит, время
// сборки, версия Go) внедряются через -ldflags -X при сборке в Makefile;
// без них — значения по умолчанию "unknown".
package version

import (
	_ "embed"
	"fmt"
	"strings"
	"time"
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

// msk — фиксированная зона UTC+3 (правило репозитория: время всегда в MSK).
var msk = time.FixedZone("MSK", 3*60*60)

// Line возвращает строку версии для CLI по гайду VERSIONING §7:
//
//	<app> version <Version> (commit <≤7 символов>, built <RFC3339 в MSK>)
//
// Коммит длиннее 7 символов усекается; неинтерпретируемое время сборки
// выводится как есть, без суффикса зоны.
func Line(app string) string {
	commit := GitCommit
	if len(commit) > 7 {
		commit = commit[:7]
	}
	built := BuildTime
	if t, err := time.Parse(time.RFC3339, BuildTime); err == nil {
		built = t.In(msk).Format("2006-01-02T15:04") + " MSK"
	}
	return fmt.Sprintf("%s version %s (commit %s, built %s)", app, Version, commit, built)
}
