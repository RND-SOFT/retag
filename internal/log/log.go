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
	"os"
	"strings"
)

// ANSI-коды разметки (спека, раздел 9: жёлтый — теги/имена,
// зелёный/циан — статусы релиза, приглушённый серый — debug).
const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiCyan   = "\x1b[36m"
	ansiGray   = "\x1b[90m" // bright black (light black в colorize)
)

// Logger — последовательный логгер с отступами и опциональной
// ANSI-разметкой.
type Logger struct {
	w      io.Writer // приёмник вывода
	debug  bool      // печать Debugf (уровень debug, --verbose)
	indent int       // текущий отступ в пробелах (неотрицательный)
	colors bool      // обёртка цветовых методов в ANSI-коды
}

// New создаёт логгер с выводом в w.
//
// Цвета включаются, только если w — терминал (TTY) и переменная
// окружения NO_COLOR не задана: любое непустое значение NO_COLOR
// отключает цвета (стандарт no-color.org). В тестах bytes.Buffer
// не является TTY, поэтому цвета автоматически выключены.
func New(w io.Writer, debug bool) *Logger {
	return NewWithColors(w, debug, isTTY(w) && os.Getenv("NO_COLOR") == "")
}

// NewWithColors — конструктор с явным управлением цветами;
// предназначен для тестов ANSI-разметки (New делегирует сюда).
func NewWithColors(w io.Writer, debug, colors bool) *Logger {
	return &Logger{w: w, debug: debug, colors: colors}
}

// Infof печатает сообщение info-уровня: одна строка вида
// «отступ + fmt.Sprintf(format, a...) + "\n"».
// Пустой формат или пустой итоговый текст не печатаются.
func (l *Logger) Infof(format string, a ...any) {
	l.write("", format, a...)
}

// Debugf печатает сообщение debug-уровня (HTTP-запросы в --verbose,
// спека, раздел 9) — только при включённом debug; сообщение окрашивается
// приглушённым серым (при включённых цветах).
func (l *Logger) Debugf(format string, a ...any) {
	if !l.debug {
		return
	}
	l.writeColored(ansiGray, "", format, a...)
}

// Errorf печатает сообщение об ошибке: одна строка с префиксом
// "ERROR: " после отступа.
func (l *Logger) Errorf(format string, a ...any) {
	l.write("ERROR: ", format, a...)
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

// writeColored печатает одну строку, окрашивая итоговое сообщение в ANSI-код
// (пустой код — без окрашивания): отступ + prefix + сообщение + "\n".
func (l *Logger) writeColored(code, prefix, format string, a ...any) {
	if l.w == nil || format == "" {
		return
	}
	msg := fmt.Sprintf(format, a...)
	if msg == "" {
		return
	}
	if code != "" && l.colors {
		msg = code + msg + ansiReset
	}
	fmt.Fprintln(l.w, l.padding()+prefix+msg)
}

// padding возвращает строку текущего отступа.
func (l *Logger) padding() string {
	return strings.Repeat(" ", l.indent)
}

// colorize оборачивает s в ANSI-код только при включённых цветах;
// пустая строка не оборачивается.
func (l *Logger) colorize(code, s string) string {
	if !l.colors || s == "" {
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

// isTTY сообщает, является ли w символьным устройством (терминалом).
// Проверка без внешних зависимостей: *os.File и режим ModeCharDevice.
func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}
