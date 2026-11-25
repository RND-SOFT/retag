// Package apierr содержит общий тип ошибок HTTP API для клиентов
// GitLab и Docker Registry (спека, раздел 10: текст ответа — часть ошибки).
package apierr

import (
	"fmt"
	"strings"
)

// Error описывает неудачный HTTP-запрос к внешнему API.
type Error struct {
	Method string // HTTP-метод, напр. "GET"
	URL    string // URL запроса (без учётных данных)
	Status int    // HTTP-статус, напр. 404
	Body   string // тело ответа (обрезается при выводе)
}

// Error реализует error. Тело ответа приводится к одной строке и обрезается
// до разумной длины — в нём реестр/GitLab передают причину ошибки.
func (e *Error) Error() string {
	body := strings.Join(strings.Fields(e.Body), " ")
	if len(body) > 300 {
		body = body[:300] + "…"
	}
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.URL, e.Status, body)
}

// New собирает ошибку из ответа.
func New(method, url string, status int, body string) *Error {
	return &Error{Method: method, URL: url, Status: status, Body: body}
}
