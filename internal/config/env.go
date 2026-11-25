// Package config — хелперы чтения переменных окружения (спека,
// docs/FUNCTIONAL.md, раздел 8 «Переменные окружения»).
//
// Precedence значений опций: флаг CLI > env > значение по умолчанию.
// Хелперы пакета реализуют env-fallback: значение по умолчанию
// возвращается, только если переменная отсутствует (для EnvBool —
// также при невалидном значении); сам precedence реализуется
// в слое CLI, где флаг имеет приоритет над переменной.
package config

import (
	"os"
	"strconv"
)

// Env возвращает значение переменной окружения key; если переменная
// отсутствует — def. Заданная пустая строка считается значением
// и возвращается как есть.
func Env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

// EnvBool читает переменную окружения key как boolean
// (strconv.ParseBool: true/1/t/T, false/0/f/F, в любом регистре).
// Переменная отсутствует или её значение невалидно — возвращается def.
func EnvBool(key string, def bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
