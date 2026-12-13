package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func perform(router http.Handler, method, target, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestGinPortPreservesHTTPTaskContract(t *testing.T) {
	router := newRouter()

	health := perform(router, http.MethodGet, "/health", "")
	if health.Code != http.StatusOK || health.Body.String() != `{"status":"ok"}` {
		t.Fatalf("health: %d %s", health.Code, health.Body)
	}
	if got := perform(router, http.MethodGet, "/tasks", ""); got.Code != http.StatusOK || got.Body.String() != "[]" {
		t.Fatalf("empty list: %d %s", got.Code, got.Body)
	}

	created := perform(router, http.MethodPost, "/tasks", `{"title":"  check Gin  "}`)
	if created.Code != http.StatusCreated || created.Body.String() != "{\"id\":1,\"title\":\"check Gin\",\"done\":false}" {
		t.Fatalf("create: %d %s", created.Code, created.Body)
	}

	for _, body := range []string{
		`{`,
		`{"title":"   "}`,
		`{"title":"valid","unknown":true}`,
		`{"title":"first"}{"title":"second"}`,
		`{"title":"ok"}` + strings.Repeat(" ", maxRequestBytes),
	} {
		before := perform(router, http.MethodGet, "/tasks", "").Body.String()
		response := perform(router, http.MethodPost, "/tasks", body)
		if response.Code != http.StatusBadRequest {
			t.Errorf("invalid body %q: got %d %s", body, response.Code, response.Body)
		}
		if after := perform(router, http.MethodGet, "/tasks", "").Body.String(); after != before {
			t.Errorf("invalid body changed tasks: before %s after %s", before, after)
		}
	}

	done := perform(router, http.MethodPatch, "/tasks/1/done", "")
	if done.Code != http.StatusOK || done.Body.String() != "{\"id\":1,\"title\":\"check Gin\",\"done\":true}" {
		t.Fatalf("complete: %d %s", done.Code, done.Body)
	}
	if repeated := perform(router, http.MethodPatch, "/tasks/1/done", ""); repeated.Code != http.StatusOK || repeated.Body.String() != done.Body.String() {
		t.Fatalf("repeat complete: %d %s", repeated.Code, repeated.Body)
	}
	for _, path := range []string{"/tasks/0/done", "/tasks/999/done"} {
		if response := perform(router, http.MethodPatch, path, ""); response.Code != http.StatusNotFound {
			t.Errorf("%s: got %d %s", path, response.Code, response.Body)
		}
	}

	if response := perform(router, http.MethodDelete, "/tasks", ""); response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET, POST" {
		t.Fatalf("method contract: %d Allow=%q body=%s", response.Code, response.Header().Get("Allow"), response.Body)
	}
	if response := perform(router, http.MethodGet, "/missing", ""); response.Code != http.StatusNotFound || response.Body.String() != `{"error":"route not found"}` {
		t.Fatalf("unknown route: %d %s", response.Code, response.Body)
	}

	second := perform(router, http.MethodPost, "/tasks", `{"title":"second"}`)
	if second.Code != http.StatusCreated || !strings.Contains(second.Body.String(), `"id":2`) {
		t.Fatalf("rejected requests consumed an ID: %d %s", second.Code, second.Body)
	}
}
