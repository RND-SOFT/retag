// Package log — простой последовательный логгер (спека,
// docs/FUNCTIONAL.md, раздел 9 «Логирование»).
//
// Вывод — в произвольный io.Writer (в CLI это STDOUT), уровень по
// умолчанию info: сообщения Debugf печатаются только при debug=true
// (глобальная опция --verbose). Вложенные блоки (сервис → образы →
// операции) сдвигаются отступами: один уровень вложенности — 2 пробела
// (спека, раздел 9), управление отступом — методы Shift/Unshift.
//
// Логгер намеренно последовательный: без горутин и мьютексов —
// сдвигаемые отступы не переживают конкурентный доступ.
package log

import (
	"fmt"
	"io"
	"strings"
)

// ANSI-коды разметки (спека, раздел 9: жёлтый — теги/имена,
// зелёный/циан — статусы релиза, приглушённый серый — debug;
// предупреждение — ярко-жёлтый, ошибка — ярко-красный).
const (
	ansiReset        = "\x1b[0m"
	ansiBold         = "\x1b[1m"
	ansiGreen        = "\x1b[32m"
	ansiYellow       = "\x1b[33m"
	ansiCyan         = "\x1b[36m"
	ansiGray         = "\x1b[90m" // bright black
	ansiBrightYellow = "\x1b[1;93m"
	ansiBrightRed    = "\x1b[1;91m"
)

// Logger — последовательный логгер с отступами и ANSI-разметкой.
type Logger struct {
	w      io.Writer // приёмник вывода
	debug  bool      // печать Debugf (уровень debug, --verbose)
	indent int       // текущий отступ в пробелах (неотрицательный)
}

// New создаёт логгер с выводом в w.
//
// Цвета включаются безусловно: независимо от того, является ли w
// терминалом (TTY), и от переменных окружения — NO_COLOR игнорируется.
func New(w io.Writer, debug bool) *Logger {
	return &Logger{w: w, debug: debug}
}

// Infof печатает сообщение info-уровня: одна строка вида
// «отступ + fmt.Sprintf(format, a...) + "\n"».
// Пустой формат или пустой итоговый текст не печатаются.
func (l *Logger) Infof(format string, a ...any) {
	l.write("", format, a...)
}

// Debugf печатает сообщение debug-уровня (HTTP-запросы в --verbose,
// спека, раздел 9) — только при включённом debug; сообщение окрашивается
// приглушённым серым.
func (l *Logger) Debugf(format string, a ...any) {
	if !l.debug {
		return
	}
	l.writeColored(ansiGray, "", format, a...)
}

// Warnf печатает предупреждение: одна строка с префиксом "WARNING: "
// после отступа; вся строка (префикс и сообщение) окрашена ярко-жёлтым.
func (l *Logger) Warnf(format string, a ...any) {
	l.writeColored(ansiBrightYellow, "WARNING: ", format, a...)
}

// Errorf печатает сообщение об ошибке: одна строка с префиксом
// "ERROR: " после отступа; вся строка окрашена ярко-красным.
func (l *Logger) Errorf(format string, a ...any) {
	l.writeColored(ansiBrightRed, "ERROR: ", format, a...)
}

// Shift увеличивает текущий отступ на n пробелов; n может быть
// отрицательным, но отступ не опускается ниже нуля.
//
// Один уровень вложенности — 2 пробела (спека, раздел 9):
// вход во вложенный блок — Shift(2), выход — Unshift(2).
func (l *Logger) Shift(n int) {
	l.indent += n
	if l.indent < 0 {
		l.indent = 0
	}
}

// Unshift уменьшает текущий отступ на n пробелов (не ниже нуля),
// эквивалентно Shift(-n).
func (l *Logger) Unshift(n int) {
	l.Shift(-n)
}

// write печатает одну строку: отступ + prefix + сообщение + "\n".
func (l *Logger) write(prefix, format string, a ...any) {
	l.writeColored("", prefix, format, a...)
}

// writeColored печатает одну строку, окрашивая prefix+сообщение в
// ANSI-код целиком (пустой код — без окрашивания):
// отступ + prefix + сообщение + "\n".
func (l *Logger) writeColored(code, prefix, format string, a ...any) {
	if l.w == nil || format == "" {
		return
	}
	msg := fmt.Sprintf(format, a...)
	if msg == "" {
		return
	}
	line := prefix + msg
	if code != "" {
		line = code + line + ansiReset
	}
	_, _ = fmt.Fprintln(l.w, l.padding()+line)
}

// padding возвращает строку текущего отступа.
func (l *Logger) padding() string {
	return strings.Repeat(" ", l.indent)
}

// colorize оборачивает s в ANSI-код; пустая строка не оборачивается.
func (l *Logger) colorize(code, s string) string {
	if s == "" {
		return s
	}
	return code + s + ansiReset
}

// Yellow — жёлтый: теги и имена (спека, раздел 9).
func (l *Logger) Yellow(s string) string { return l.colorize(ansiYellow, s) }

// Green — зелёный: статусы релиза.
func (l *Logger) Green(s string) string { return l.colorize(ansiGreen, s) }

// Cyan — циан: статусы релиза.
func (l *Logger) Cyan(s string) string { return l.colorize(ansiCyan, s) }

// Gray — приглушённый серый: отладочный вывод.
func (l *Logger) Gray(s string) string { return l.colorize(ansiGray, s) }

// Bold — усиление начертания (заголовки блоков).
func (l *Logger) Bold(s string) string { return l.colorize(ansiBold, s) }
