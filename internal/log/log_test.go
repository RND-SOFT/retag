package log

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDebugfVisibility проверяет, что Debugf печатается только при
// включённом debug, а Infof — всегда.
func TestDebugfVisibility(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	l.Infof("info line")
	l.Debugf("debug line")
	got := buf.String()
	if !strings.Contains(got, "info line") {
		t.Fatalf("Infof должен печататься, получено %q", got)
	}
	if strings.Contains(got, "debug line") {
		t.Fatalf("Debugf не должен печататься при debug=false, получено %q", got)
	}

	buf.Reset()
	l = New(&buf, true)
	l.Debugf("debug %d", 42)
	if got := buf.String(); got != "debug 42\n" {
		t.Fatalf("Debugf должен печататься при debug=true, получено %q", got)
	}
}

// TestShiftUnshiftIndent проверяет влияние отступов на последующие
// строки (уровень вложенности — 2 пробела).
func TestShiftUnshiftIndent(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)

	l.Infof("root")
	l.Shift(2)
	l.Infof("child")
	l.Shift(2)
	l.Infof("grandchild")
	l.Unshift(2)
	l.Infof("child again")
	l.Unshift(2)
	l.Infof("root again")

	want := "root\n  child\n    grandchild\n  child again\nroot again\n"
	if got := buf.String(); got != want {
		t.Fatalf("отступы не совпали:\nполучено: %q\nожидалось: %q", got, want)
	}
}

// TestIndentNotBelowZero проверяет, что отступ не уходит ниже нуля
// ни при Unshift, ни при отрицательном Shift.
func TestIndentNotBelowZero(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)

	l.Shift(10)
	l.Unshift(20)
	l.Infof("flat")

	l.Shift(-5)
	l.Infof("still flat")

	want := "flat\nstill flat\n"
	if got := buf.String(); got != want {
		t.Fatalf("отступ не должен уходить ниже нуля:\nполучено: %q\nожидалось: %q", got, want)
	}
}

// TestErrorfPrefix проверяет префикс "ERROR: " и отступ.
func TestErrorfPrefix(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	l.Shift(2)
	l.Errorf("boom %s", "now")
	want := "  ERROR: boom now\n"
	if got := buf.String(); got != want {
		t.Fatalf("Errorf: получено %q, ожидалось %q", got, want)
	}
}

// TestEmptyMessagesNotPrinted проверяет, что пустые формат/сообщение
// не печатаются (пустые строки не нужны).
func TestEmptyMessagesNotPrinted(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, true)
	l.Infof("")
	l.Debugf("")
	l.Errorf("")
	l.Infof("%s", "")
	if buf.Len() != 0 {
		t.Fatalf("пустые сообщения не должны печататься, получено %q", buf.String())
	}
}

// TestColorsDisabledForNonTTY: для bytes.Buffer цвета выключены —
// методы возвращают строку без ESC-последовательностей.
func TestColorsDisabledForNonTTY(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)

	for _, s := range []string{
		l.Yellow("tag"), l.Green("ok"), l.Cyan("status"),
		l.Gray("debug"), l.Bold("head"),
	} {
		if strings.ContainsRune(s, 0x1b) {
			t.Fatalf("ANSI-коды не ожидались при выключенных цветах, получено %q", s)
		}
	}
	if got := l.Yellow("tag"); got != "tag" {
		t.Fatalf("Yellow должен быть тождественным при выключенных цветах, получено %q", got)
	}
}

// TestColorsEnabled проверяет ANSI-обёртки через NewWithColors.
func TestColorsEnabled(t *testing.T) {
	var buf bytes.Buffer
	l := NewWithColors(&buf, false, true)

	cases := []struct {
		got  string
		want string
	}{
		{l.Yellow("x"), "\x1b[33mx\x1b[0m"},
		{l.Green("x"), "\x1b[32mx\x1b[0m"},
		{l.Cyan("x"), "\x1b[36mx\x1b[0m"},
		{l.Gray("x"), "\x1b[90mx\x1b[0m"},
		{l.Bold("x"), "\x1b[1mx\x1b[0m"},
		{l.Yellow(""), ""},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Fatalf("цвет не совпал: получено %q, ожидалось %q", c.got, c.want)
		}
	}

	// Цветной фрагмент внутри сообщения — ожидаемое применение в CLI
	// (фрагент передаётся аргументом, а не строкой формата).
	l.Infof("%s", l.Yellow("tagged"))
	if got := buf.String(); got != "\x1b[33mtagged\x1b[0m\n" {
		t.Fatalf("цветной фрагмент в сообщении: получено %q", got)
	}
}

// TestNewColorsTTYAndNoColor проверяет включение цветов в New:
// /dev/null — символьное устройство (TTY-эвристика), NO_COLOR
// отключает цвета при любом непустом значении.
func TestNewColorsTTYAndNoColor(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("не удалось открыть %s: %v", os.DevNull, err)
	}
	defer f.Close()

	if !isTTY(f) {
		t.Fatalf("%s должен определяться как TTY", os.DevNull)
	}

	// TTY + NO_COLOR отсутствует или пуст → цвета включены
	// (стандарт no-color.org: отключает только непустое значение).
	t.Setenv("NO_COLOR", "")
	if l := New(f, false); !l.colors {
		t.Fatal("цвета должны быть включены для TTY без NO_COLOR")
	}

	// NO_COLOR задан непустым значением → цвета выключены.
	t.Setenv("NO_COLOR", "1")
	if l := New(f, false); l.colors {
		t.Fatal("цвета должны быть выключены при заданном NO_COLOR")
	}
}

// TestIsTTY проверяет TTY-эвристику: не-файл и обычный файл — не TTY.
func TestIsTTY(t *testing.T) {
	if isTTY(&bytes.Buffer{}) {
		t.Fatal("bytes.Buffer не является TTY")
	}

	f, err := os.Create(filepath.Join(t.TempDir(), "not-tty"))
	if err != nil {
		t.Fatalf("не удалось создать временный файл: %v", err)
	}
	defer f.Close()
	if isTTY(f) {
		t.Fatal("обычный файл не является TTY")
	}
}

// TestDebugfGrayColor — debug-вывод окрашивается приглушённым серым
// (спека 9: отладочный вывод — серый).
func TestDebugfGrayColor(t *testing.T) {
	var buf bytes.Buffer
	lg := NewWithColors(&buf, true, true)

	lg.Debugf("HTTP GET %s → 200", "https://host/api")

	got := buf.String()
	if !strings.Contains(got, "\x1b[90m") {
		t.Errorf("Debugf must be gray-colored, got: %q", got)
	}
	if !strings.Contains(got, "HTTP GET https://host/api → 200") {
		t.Errorf("Debugf must contain the message, got: %q", got)
	}
}
