package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestTaskRoundTrip(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&Task{}, &TaskEvent{}); err != nil {
		t.Fatal(err)
	}
	router := newRouter(db)
	send := func(method, path, body string, want int) Task {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		var task Task
		if err := json.Unmarshal(w.Body.Bytes(), &task); err != nil {
			t.Fatal(err)
		}
		return task
	}
	a := send("POST", "/tasks", `{"title":"  核对发票  "}`, 201)
	if a.ID == 0 || a.Title != "核对发票" || a.Done {
		t.Fatal(a)
	}
	path := fmt.Sprintf("/tasks/%d/done", a.ID)
	for i := 0; i < 2; i++ {
		b := send("PATCH", path, "", 200)
		if b.ID != a.ID || !b.Done {
			t.Fatal(b)
		}
	}
	var events []TaskEvent
	if err := db.Where("task_id = ?", a.ID).Order("id").Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Action != "created" || events[1].Action != "completed" {
		t.Fatalf("events: %+v", events)
	}
}
