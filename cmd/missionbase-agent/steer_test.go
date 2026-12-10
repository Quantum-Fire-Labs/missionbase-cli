package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Steer or queue (#900): task message to another agent busy on the task.

func TestTaskMessageSteerAndQueueSendTheMode(t *testing.T) {
	for _, mode := range []string{"steer", "queue"} {
		var got map[string]string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/tasks/123/comments" {
				t.Fatalf("path = %s", r.URL.Path)
			}
			_ = json.NewDecoder(r.Body).Decode(&got)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"comment":{"id":1,"delivery":{"mode":"` + mode + `","agent":"Claude","stopped_turn":true}}}`))
		}))
		setAgentEnv(t, server.URL)
		if err := run([]string{"task", "message", "123", "--body-file", writeTextFile(t, "m.md", "Hold the push"), "--" + mode}); err != nil {
			t.Fatalf("--%s: %v", mode, err)
		}
		server.Close()
		if got["mode"] != mode || got["message"] != "Hold the push" {
			t.Fatalf("--%s payload = %v", mode, got)
		}
	}
}

func TestTaskMessageWithoutAModeSendsNone(t *testing.T) {
	var got map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":1}}`))
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "message", "123", "--body-file", writeTextFile(t, "m.md", "Progress")}); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["mode"]; ok {
		t.Fatalf("payload = %v, want no mode", got)
	}
}

func TestTaskMessageSteerAndQueueExcludeEachOther(t *testing.T) {
	err := run([]string{"task", "message", "123", "--body-file", writeTextFile(t, "m.md", "x"), "--steer", "--queue"})
	if err == nil || !strings.Contains(err.Error(), "--steer and --queue can't be used together") {
		t.Fatalf("err = %v", err)
	}
}

func TestTaskMessageToABusyAgentExitsFourWithTheServersMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":"agent_busy","message":"Claude is in the middle of a turn on #123. Send it again with --steer or --queue.","details":{"busy":"turn"}}}`))
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)

	for _, args := range [][]string{
		{"task", "message", "123", "--body-file", writeTextFile(t, "m.md", "Hold the push")},
		{"discussion", "message", "456", "--body-file", writeTextFile(t, "m.md", "Hold the push")},
	} {
		err := run(args)
		if err == nil || !strings.Contains(err.Error(), "Send it again with --steer or --queue") || exitCodeFor(err) != exitAgentBusy {
			t.Fatalf("%v: err = %v (exit %d), want exit 4", args[0], err, exitCodeFor(err))
		}
	}
	if exitAgentBusy != 4 {
		t.Fatalf("exitAgentBusy = %d", exitAgentBusy)
	}
}

func TestAnotherConflictKeepsExitThree(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":"other","message":"Nope"}}`))
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)
	err := run([]string{"task", "message", "123", "--body-file", writeTextFile(t, "m.md", "x")})
	if exitCodeFor(err) != exitConflict {
		t.Fatalf("exit = %d, want %d", exitCodeFor(err), exitConflict)
	}
}

func TestDiscussionMessageSendsTheMode(t *testing.T) {
	var got map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/conversations/456/comments" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":1}}`))
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)
	if err := run([]string{"discussion", "message", "456", "--body-file", writeTextFile(t, "m.md", "Go"), "--steer"}); err != nil {
		t.Fatal(err)
	}
	if got["mode"] != "steer" {
		t.Fatalf("payload = %v", got)
	}
}

func TestDeliveryNote(t *testing.T) {
	cases := map[string]string{
		`{"comment":{"delivery":{"mode":"steer","agent":"Claude","stopped_turn":true}}}`:  "Steered: Claude's turn is stopping; your message is its next turn.",
		`{"comment":{"delivery":{"mode":"steer","agent":"Claude","stopped_turn":false}}}`: "Steered: Claude gets your message now.",
		`{"comment":{"delivery":{"mode":"queue","agent":"Claude"}}}`:                      "Queued: Claude gets your message once it's done.",
		`{"comment":{"id":1}}`: "",
	}
	for body, want := range cases {
		if got := deliveryNote([]byte(body)); got != want {
			t.Errorf("deliveryNote(%s) = %q, want %q", body, got, want)
		}
	}
}
