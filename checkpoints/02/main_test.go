package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func checkpointRequest(router http.Handler, method, target, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestInputRulesPreserveThePreviousTaskContract(t *testing.T) {
	router := newRouter()
	for _, body := range []string{
		`{`,
		`{"title":"   "}`,
		`{"title":"valid","unknown":true}`,
		`{"title":"one"}{"title":"two"}`,
		`{"title":"` + strings.Repeat("中", 121) + `"}`,
		`{"title":"ok"}` + strings.Repeat(" ", maxRequestBytes),
	} {
		before := checkpointRequest(router, http.MethodGet, "/tasks", "").Body.String()
		response := checkpointRequest(router, http.MethodPost, "/tasks", body)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid body %q: %d %s", body, response.Code, response.Body)
		}
		if after := checkpointRequest(router, http.MethodGet, "/tasks", "").Body.String(); after != before {
			t.Fatalf("invalid request changed state: before %s after %s", before, after)
		}
	}

	create := checkpointRequest(router, http.MethodPost, "/tasks", `{"title":"  valid  "}`)
	var created Task
	if create.Code != http.StatusCreated || json.Unmarshal(create.Body.Bytes(), &created) != nil {
		t.Fatalf("create: %d %s", create.Code, create.Body)
	}
	if created.ID != 1 || created.Title != "valid" || created.Done {
		t.Fatalf("unexpected created task: %+v", created)
	}
	maxTitle := checkpointRequest(router, http.MethodPost, "/tasks", `{"title":"`+strings.Repeat("中", 120)+`"}`)
	if maxTitle.Code != http.StatusCreated {
		t.Fatalf("120 Unicode code points should be accepted: %d %s", maxTitle.Code, maxTitle.Body)
	}

	complete := checkpointRequest(router, http.MethodPatch, "/tasks/1/done", "")
	var updated Task
	if complete.Code != http.StatusOK || json.Unmarshal(complete.Body.Bytes(), &updated) != nil || !updated.Done {
		t.Fatalf("complete: %d %s", complete.Code, complete.Body)
	}
	repeated := checkpointRequest(router, http.MethodPatch, "/tasks/1/done", "")
	if repeated.Code != http.StatusOK || repeated.Body.String() != complete.Body.String() {
		t.Fatalf("repeat completion changed the result: %d %s", repeated.Code, repeated.Body)
	}
	for _, path := range []string{"/tasks/0/done", "/tasks/99/done"} {
		if response := checkpointRequest(router, http.MethodPatch, path, ""); response.Code != http.StatusNotFound {
			t.Errorf("%s: got %d %s", path, response.Code, response.Body)
		}
	}

	list := checkpointRequest(router, http.MethodGet, "/tasks", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"done":true`) || !strings.Contains(list.Body.String(), strings.Repeat("中", 120)) {
		t.Fatalf("list did not retain completion: %d %s", list.Code, list.Body)
	}
}
