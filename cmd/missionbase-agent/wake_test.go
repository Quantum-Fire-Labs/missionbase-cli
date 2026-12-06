package main

import (
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testWakeJSON = `{"wake":{"id":12,"note":"Check the deploy settled","agent":{"id":3,"slug":"prime"},"task":{"id":412,"title":"Deploy"},"schedule":"weekdays 08:30","time_zone":"America/Winnipeg","next_at_local":"Mon 2026-12-07 08:30","status":"scheduled","mode":"turn","runs_count":0}}`

func TestParseWakeAtReadsTimesOnThisMachinesClock(t *testing.T) {
	zone := time.FixedZone("UTC-5", -5*3600)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, zone) // a Monday
	cases := map[string]string{
		"11:30":                     "2026-12-07 11:30",
		"9:30":                      "2026-12-08 09:30", // passed today: tomorrow
		"2pm":                       "2026-12-07 14:00",
		"2:15 pm":                   "2026-12-07 14:15",
		"12am":                      "2026-12-08 00:00",
		"tomorrow 9am":              "2026-12-08 09:00",
		"today 17:00":               "2026-12-07 17:00",
		"fri 14:00":                 "2026-12-11 14:00",
		"monday 9:00":               "2026-12-14 09:00", // a weekday is its next one
		"2026-12-25 08:00":          "2026-12-25 08:00",
		"2026-12-08T09:00:00-05:00": "2026-12-08 09:00",
	}
	for input, want := range cases {
		got, err := parseWakeAt(input, now)
		if err != nil {
			t.Errorf("%q: %v", input, err)
			continue
		}
		if s := got.In(zone).Format("2006-01-02 15:04"); s != want {
			t.Errorf("%q = %s, want %s", input, s, want)
		}
	}
	for _, input := range []string{"", "9", "13pm", "25:00", "soon", "today 9:00", "funday 9:00", "next week"} {
		if _, err := parseWakeAt(input, now); err == nil {
			t.Errorf("%q was accepted", input)
		}
	}
}

func TestParseWakeInReadsDurations(t *testing.T) {
	for input, want := range map[string]time.Duration{"30m": 30 * time.Minute, "2h": 2 * time.Hour, "1d": 24 * time.Hour, "1h30m": 90 * time.Minute, "45 min": 45 * time.Minute} {
		if got, err := parseWakeIn(input); err != nil || got != want {
			t.Errorf("%q = %v, %v; want %v", input, got, err, want)
		}
	}
	for _, input := range []string{"", "2", "2x", "0m", "-1h"} {
		if _, err := parseWakeIn(input); err == nil {
			t.Errorf("%q was accepted", input)
		}
	}
}

func TestWakeAddSendsARepeatOnATaskForAnotherAgent(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/agent/wakes": fixed(201, testWakeJSON),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "wake", "add", "--every", "weekdays 08:30", "--task", "#412", "--agent", "@prime", "--quiet", "Nothing new", "Check", "the deploy settled")
	if err != nil {
		t.Fatal(err)
	}
	req := (*requests)[0]
	want := map[string]any{"every": "weekdays 08:30", "task_id": float64(412), "agent": "prime", "quiet": "Nothing new", "note": "Check the deploy settled"}
	if req.slug != "missionbase-dev" || !reflect.DeepEqual(req.payload, want) {
		t.Fatalf("slug %q payload = %#v", req.slug, req.payload)
	}
	if out != "Wake 12 set for prime: every weekdays 08:30, next Mon 2026-12-07 08:30\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestWakeAddInSendsAnAbsoluteTime(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/agent/wakes": fixed(201, testWakeJSON),
	})
	setAgentEnv(t, server.URL)

	before := time.Now()
	if _, err := runCapture(t, "wake", "add", "--in", "2h", "Look again"); err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, (*requests)[0].payload["at"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if d := at.Sub(before); d < 2*time.Hour-time.Second || d > 2*time.Hour+time.Minute {
		t.Fatalf("at is %v from now", d)
	}
}

func TestWakeAddBackgroundSendsRunOptionsWithThisFolder(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/agent/wakes": fixed(201, testWakeJSON),
	})
	setAgentEnv(t, server.URL)
	cwd, _ := os.Getwd()

	if _, err := runCapture(t, "wake", "add", "--every", "Mon..Fri 08..16:00", "--background", "--cli", "claude", "--permission-mode", "auto", "--arg", "--chrome", "Check email"); err != nil {
		t.Fatal(err)
	}
	payload := (*requests)[0].payload
	want := map[string]any{"cli": "claude", "permission_mode": "auto", "cwd": cwd, "args": []any{"--chrome"}}
	if payload["background"] != true || !reflect.DeepEqual(payload["run_options"], want) {
		t.Fatalf("payload = %#v", payload)
	}
}

func TestWakeAddRefusesBeforeSending(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){})
	setAgentEnv(t, server.URL)
	refusals := map[string][]string{
		"give the note":           {"wake", "add", "--in", "1h"},
		"one of --at, --in":       {"wake", "add", "note"},
		"one of --at, --in or":    {"wake", "add", "--in", "1h", "--every", "2h", "note"},
		"go with --background":    {"wake", "add", "--in", "1h", "--cli", "agy", "note"},
		"a task id is a number":   {"wake", "add", "--in", "1h", "--task", "abc", "note"},
		"unknown wake add option": {"wake", "add", "--in", "1h", "--bogus", "note"},
		"--in takes a duration":   {"wake", "add", "--in", "soon", "note"},
	}
	for message, args := range refusals {
		if _, err := runCapture(t, args...); err == nil || !strings.Contains(err.Error(), message) {
			t.Errorf("%v: err = %v, want %q", args, err, message)
		}
	}
	if len(*requests) != 0 {
		t.Fatalf("requests = %#v", *requests)
	}
}

func TestWakeLsShowAndCancel(t *testing.T) {
	list := `{"wakes":[` + strings.TrimSuffix(strings.TrimPrefix(testWakeJSON, `{"wake":`), "}") +
		`,{"id":13,"note":"Check email\nand Quo","agent":{"slug":"prime"},"schedule":"2h","next_at_local":"Mon 2026-12-07 10:00","status":"scheduled","mode":"background","last_result":"Nothing new","last_result_at":"2026-12-07T14:00:00Z"}]}`
	cancelled := strings.Replace(testWakeJSON, `"status":"scheduled"`, `"status":"cancelled"`, 1)
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/agent/wakes":       fixed(200, list),
		"DELETE /api/v1/agent/wakes/12": fixed(200, cancelled),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "wake", "ls", "--all", "--agent", "prime")
	if err != nil {
		t.Fatal(err)
	}
	if (*requests)[0].query != "status=all&agent=prime" {
		t.Fatalf("query = %q", (*requests)[0].query)
	}
	want := "12  prime  every weekdays 08:30, next Mon 2026-12-07 08:30  #412: Check the deploy settled\n" +
		"13  prime  every 2h, next Mon 2026-12-07 10:00, background  Check email  (last: Nothing new)\n"
	if out != want {
		t.Fatalf("output = %q", out)
	}

	out, err = runCapture(t, "wake", "cancel", "12")
	if err != nil || out != "Cancelled wake 12 (#412: Check the deploy settled)\n" {
		t.Fatalf("cancel = %q, %v", out, err)
	}
	if _, err := runCapture(t, "wake", "show", "x"); err == nil {
		t.Fatal("a non-numeric id was accepted")
	}
}
