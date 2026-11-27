package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFindMatch(t *testing.T) {
	movies := []Movie{
		{Name: "Focker In-Law"},
		{Name: "Avengers: Doomsday"},
		{Name: "Hexed"},
	}

	cases := []struct {
		name    string
		phrases []string
		want    string
		found   bool
	}{
		{"exact with punctuation", []string{"avengers doomsday"}, "Avengers: Doomsday", true},
		{"case and spacing", []string{"AVENGERS   DOOMSDAY"}, "Avengers: Doomsday", true},
		{"multi phrase", []string{"spider man", "avengers doomsday"}, "Avengers: Doomsday", true},
		{"no match", []string{"superman"}, "", false},
		{"partial word must not match", []string{"doom"}, "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := findMatch(movies, tc.phrases)
			if ok != tc.found {
				t.Fatalf("found = %v, want %v", ok, tc.found)
			}
			if ok && got.Name != tc.want {
				t.Fatalf("matched %q, want %q", got.Name, tc.want)
			}
		})
	}
}

type ntfyCapture struct {
	mu     sync.Mutex
	count  int
	title  string
	prio   string
	attach string
	body   string
	fail   bool
}

func (n *ntfyCapture) handler(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.count++
	n.title = r.Header.Get("Title")
	n.prio = r.Header.Get("Priority")
	n.attach = r.Header.Get("Attach")
	body, _ := io.ReadAll(r.Body)
	n.body = string(body)
	if n.fail {
		http.Error(w, "nope", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"id":"test","event":"message"}`))
}

func catalogHandler(t *testing.T, movies []Movie) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("catalog method = %s, want POST", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(apiResponse{
			Status:  200,
			Message: "Movies retrieved successfully",
			Movies:  movies,
		})
	}
}

func TestCheckOnceNotifiesOnceAndPersistsState(t *testing.T) {
	api := httptest.NewServer(catalogHandler(t, []Movie{
		{Name: "Focker In-Law"},
		{Name: "Avengers: Doomsday", Languages: "English", Runtime: "2 hr 30 mins", Genre: "Action"},
	}))
	defer api.Close()

	capture := &ntfyCapture{}
	ntfy := httptest.NewServer(http.HandlerFunc(capture.handler))
	defer ntfy.Close()

	stateFile := filepath.Join(t.TempDir(), "state.json")
	app := NewApp(Config{
		APIURL:      api.URL,
		NtfyServer:  ntfy.URL,
		NtfyTopic:   "test-topic",
		AttachURL:   "https://example.com/doom.jpg",
		ClickURL:    "https://otapp.co.tz/movie",
		Phrases:     []string{"avengers doomsday"},
		Interval:    time.Minute,
		StateFile:   stateFile,
		HTTPTimeout: 5 * time.Second,
	})

	if err := app.CheckOnce(context.Background()); err != nil {
		t.Fatalf("first check: %v", err)
	}
	if capture.count != 1 {
		t.Fatalf("notification count = %d, want 1", capture.count)
	}
	if capture.prio != "high" {
		t.Errorf("priority = %q, want high", capture.prio)
	}
	if capture.attach != "https://example.com/doom.jpg" {
		t.Errorf("attach = %q", capture.attach)
	}
	if !strings.Contains(capture.title, "Avengers: Doomsday") {
		t.Errorf("title = %q", capture.title)
	}
	if !strings.Contains(capture.body, "Avengers: Doomsday") {
		t.Errorf("body missing movie name: %q", capture.body)
	}

	// A second poll must not notify again.
	if err := app.CheckOnce(context.Background()); err != nil {
		t.Fatalf("second check: %v", err)
	}
	if capture.count != 1 {
		t.Fatalf("notification count after second poll = %d, want 1", capture.count)
	}

	var st watcherState
	b, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatalf("parse state: %v", err)
	}
	if !st.Notified || st.MatchedName != "Avengers: Doomsday" || st.NotifiedAt == nil {
		t.Fatalf("unexpected state: %+v", st)
	}
}

func TestCheckOnceNoMatchDoesNotNotify(t *testing.T) {
	api := httptest.NewServer(catalogHandler(t, []Movie{{Name: "Hexed"}, {Name: "Focker In-Law"}}))
	defer api.Close()

	capture := &ntfyCapture{}
	ntfy := httptest.NewServer(http.HandlerFunc(capture.handler))
	defer ntfy.Close()

	app := NewApp(Config{
		APIURL:      api.URL,
		NtfyServer:  ntfy.URL,
		NtfyTopic:   "test-topic",
		Phrases:     []string{"avengers doomsday"},
		Interval:    time.Minute,
		StateFile:   filepath.Join(t.TempDir(), "state.json"),
		HTTPTimeout: 5 * time.Second,
	})

	if err := app.CheckOnce(context.Background()); err != nil {
		t.Fatalf("check: %v", err)
	}
	if capture.count != 0 {
		t.Fatalf("notification count = %d, want 0", capture.count)
	}
}

func TestCheckOnceRetriesFailedNotification(t *testing.T) {
	api := httptest.NewServer(catalogHandler(t, []Movie{{Name: "Avengers: Doomsday"}}))
	defer api.Close()

	capture := &ntfyCapture{fail: true}
	ntfy := httptest.NewServer(http.HandlerFunc(capture.handler))
	defer ntfy.Close()

	stateFile := filepath.Join(t.TempDir(), "state.json")
	app := NewApp(Config{
		APIURL:      api.URL,
		NtfyServer:  ntfy.URL,
		NtfyTopic:   "test-topic",
		Phrases:     []string{"avengers doomsday"},
		Interval:    time.Minute,
		StateFile:   stateFile,
		HTTPTimeout: 5 * time.Second,
	})

	if err := app.CheckOnce(context.Background()); err == nil {
		t.Fatal("expected the first check to fail when ntfy fails")
	}

	var st watcherState
	b, _ := os.ReadFile(stateFile)
	_ = json.Unmarshal(b, &st)
	if st.Notified {
		t.Fatal("state must not be marked notified after a failed push")
	}

	// Recover the provider and retry: the notification must go out and only
	// then mark the state.
	capture.mu.Lock()
	capture.fail = false
	capture.mu.Unlock()
	if err := app.CheckOnce(context.Background()); err != nil {
		t.Fatalf("retry check: %v", err)
	}
	if capture.count != 2 {
		t.Fatalf("notification attempts = %d, want 2", capture.count)
	}
	b, _ = os.ReadFile(stateFile)
	_ = json.Unmarshal(b, &st)
	if !st.Notified {
		t.Fatal("state should be notified after a successful retry")
	}
}

func TestSendTestIncludesAttachmentAndPriority(t *testing.T) {
	capture := &ntfyCapture{}
	ntfy := httptest.NewServer(http.HandlerFunc(capture.handler))
	defer ntfy.Close()

	app := NewApp(Config{
		NtfyServer:  ntfy.URL,
		NtfyTopic:   "test-topic",
		AttachURL:   "https://example.com/doom.jpg",
		ClickURL:    "https://otapp.co.tz/movie",
		HTTPTimeout: 5 * time.Second,
	})

	if err := app.SendTest(context.Background()); err != nil {
		t.Fatalf("send test: %v", err)
	}
	if capture.count != 1 || capture.prio != "high" || capture.attach == "" {
		t.Fatalf("unexpected capture: %+v", capture)
	}
	if !strings.Contains(capture.title, "test") {
		t.Fatalf("title = %q", capture.title)
	}
}
