package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuth(t *testing.T) {
	t.Setenv("OTTER_TOKEN", "0123456789abcdef")
	a := API{}
	r := a.router()
	for _, test := range []struct {
		host, body, token string
		want              int
	}{
		{"remote", "{}", "", 403}, {"127.0.0.1:8790", "{}", "", 403}, {"127.0.0.1:8790", `{"fault":"unknown"}`, "Bearer 0123456789abcdef", 400},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/experiments", strings.NewReader(test.body))
		req.Host = test.host
		req.Header.Set("Authorization", test.token)
		req.Header.Set("X-OtterOps", "console")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != test.want {
			t.Errorf("unexpected %d", w.Code)
		}
	}
}
