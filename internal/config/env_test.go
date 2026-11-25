package config

import "testing"

// TestEnv проверяет Env: отсутствие переменной, присутствие,
// пустое значение как осмысленное.
func TestEnv(t *testing.T) {
	const key = "RETAG_CONFIG_TEST_STRING"

	t.Run("absent", func(t *testing.T) {
		if got := Env(key, "default"); got != "default" {
			t.Fatalf("Env(%q, %q) = %q, ожидалось %q", key, "default", got, "default")
		}
	})

	t.Run("present", func(t *testing.T) {
		t.Setenv(key, "value")
		if got := Env(key, "default"); got != "value" {
			t.Fatalf("Env(%q, %q) = %q, ожидалось %q", key, "default", got, "value")
		}
	})

	t.Run("empty is a value", func(t *testing.T) {
		t.Setenv(key, "")
		if got := Env(key, "default"); got != "" {
			t.Fatalf("Env(%q, %q) = %q, ожидалась пустая строка", key, "default", got)
		}
	})
}

// TestEnvBool проверяет EnvBool: валидные и невалидные значения,
// отсутствие переменной.
func TestEnvBool(t *testing.T) {
	const key = "RETAG_CONFIG_TEST_BOOL"

	t.Run("absent", func(t *testing.T) {
		for _, def := range []bool{true, false} {
			if got := EnvBool(key, def); got != def {
				t.Fatalf("EnvBool(%q, %v) = %v, ожидалось %v", key, def, got, def)
			}
		}
	})

	t.Run("valid values", func(t *testing.T) {
		cases := []struct {
			v    string
			want bool
		}{
			{"1", true},
			{"t", true},
			{"T", true},
			{"true", true},
			{"TRUE", true},
			{"True", true},
			{"0", false},
			{"f", false},
			{"F", false},
			{"false", false},
			{"FALSE", false},
		}
		for _, c := range cases {
			t.Setenv(key, c.v)
			// дефолт противоположен ожидаемому — успех определяется
			// именно значением переменной, а не дефолтом.
			if got := EnvBool(key, !c.want); got != c.want {
				t.Fatalf("EnvBool(%q=%q) = %v, ожидалось %v", key, c.v, got, c.want)
			}
		}
	})

	t.Run("invalid values", func(t *testing.T) {
		for _, v := range []string{"yes", "no", "maybe", "", "2", "true "} {
			t.Setenv(key, v)
			for _, def := range []bool{true, false} {
				if got := EnvBool(key, def); got != def {
					t.Fatalf("EnvBool(%q=%q, %v) = %v, ожидался дефолт %v", key, v, def, got, def)
				}
			}
		}
	})
}
