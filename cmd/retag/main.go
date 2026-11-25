// Command retag — утилита для управления тегами в Git (GitLab) и Docker
// (Registry V2 / Harbor) репозиториях.
//
// Функциональная спецификация: docs/FUNCTIONAL.md.
package main

import (
	"os"

	"github.com/RnD-Soft/retag/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
