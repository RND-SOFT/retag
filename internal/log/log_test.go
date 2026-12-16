package log

import (
	"bytes"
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
	if got := buf.String(); got != "\x1b[90mdebug 42\x1b[0m\n" {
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
		t.Fatalf("отступ не должен уходить ниже нуля:\nполучено %q\nожидалось %q", got, want)
	}
}

// TestErrorfPrefix проверяет префикс "ERROR: " (вся строка —
// ярко-красный) и отступ.
func TestErrorfPrefix(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	l.Shift(2)
	l.Errorf("boom %s", "now")
	want := "  \x1b[1;91mERROR: boom now\x1b[0m\n"
	if got := buf.String(); got != want {
		t.Fatalf("Errorf: получено %q, ожидалось %q", got, want)
	}
}

// TestWarnfPrefix проверяет префикс "WARNING: " (вся строка —
// ярко-жёлтый, включая префикс) и отступ.
func TestWarnfPrefix(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	l.Warnf("top level")
	l.Shift(2)
	l.Warnf("nested %s", "warn")
	want := "\x1b[1;93mWARNING: top level\x1b[0m\n" +
		"  \x1b[1;93mWARNING: nested warn\x1b[0m\n"
	if got := buf.String(); got != want {
		t.Fatalf("Warnf: получено %q, ожидалось %q", got, want)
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
	l.Warnf("")
	l.Infof("%s", "")
	if buf.Len() != 0 {
		t.Fatalf("пустые сообщения не должны печататься, получено %q", buf.String())
	}
}

// TestColorsAlwaysOn проверяет, что цвета включаются безусловно:
// writer не является терминалом (bytes.Buffer) и заданный NO_COLOR
// цвета не отключают.
func TestColorsAlwaysOn(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	var buf bytes.Buffer
	l := New(&buf, false)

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
	// (фрагмент передаётся аргументом, а не строкой формата).
	buf.Reset()
	l.Infof("%s", l.Yellow("tagged"))
	if got := buf.String(); got != "\x1b[33mtagged\x1b[0m\n" {
		t.Fatalf("цветной фрагмент в сообщении: получено %q", got)
	}
}

// TestDebugfGrayColor — debug-вывод окрашивается приглушённым серым
// (спека 9: отладочный вывод — серый).
func TestDebugfGrayColor(t *testing.T) {
	var buf bytes.Buffer
	lg := New(&buf, true)

	lg.Debugf("HTTP GET %s → 200", "https://host/api")

	got := buf.String()
	if !strings.Contains(got, "\x1b[90m") {
		t.Errorf("Debugf must be gray-colored, got: %q", got)
	}
	if !strings.Contains(got, "HTTP GET https://host/api → 200") {
		t.Errorf("Debugf must contain the message, got: %q", got)
	}
}
