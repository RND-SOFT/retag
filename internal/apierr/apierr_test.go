package apierr

import (
	"strings"
	"testing"
)

func TestError(t *testing.T) {
	e := New("GET", "https://host/api/v4/projects", 404, `{"message":"404 Project Not Found"}`)
	want := "GET https://host/api/v4/projects: HTTP 404: {\"message\":\"404 Project Not Found\"}"
	if got := e.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestErrorTrimsAndLimitsBody(t *testing.T) {
	e := New("PUT", "https://host/v2/r/manifests/t", 400,
		"line1\n  line2\n"+strings.Repeat("x", 500))
	got := e.Error()
	if !strings.Contains(got, "line1 line2") {
		t.Errorf("Error() must join lines: %q", got)
	}
	if len(got) > 350 {
		t.Errorf("Error() must limit body: len=%d", len(got))
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("Error() must end with ellipsis: %q", got)
	}
}
