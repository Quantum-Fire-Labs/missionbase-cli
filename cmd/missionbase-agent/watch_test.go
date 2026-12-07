package main

import (
	"net/http"
	"strings"
	"testing"
)

const testProjectFiveJSON = `{"project":{"id":5,"name":"Missionbase","description":null,"kind":"project","status":"in_progress","task_statuses":[],"created_at":"2026-01-01T00:00:00Z"}}`

const testWatchFiveJSON = `{"project":{"id":5,"name":"Missionbase"},"watch":{"agent":{"id":12,"name":"Claude","slug":"claude"},"terminal":"runner","machine":{"id":"core-local","name":"omarchy-m3"},"label":"Claude · runner","listening":true,"since":"2026-11-19T00:00:00Z"}}`

func TestProjectWatchShowsWhoWatchesTheLinkedProject(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/projects/5/watch": fixed(200, testWatchFiveJSON),
	})
	setAgentEnv(t, server.URL)
	t.Setenv("MISSIONBASE_AGENT_SLUG", "claude")
	root := t.TempDir()
	writeTestProjectFile(t, root, `{"project_id":5,"project_name":"Missionbase"}`)

	out, err := runCapture(t, "project", "watch", "--cwd", root)
	if err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 || (*requests)[0].method != http.MethodGet || (*requests)[0].payload != nil || (*requests)[0].slug != "claude" {
		t.Fatalf("requests = %#v", *requests)
	}
	if !strings.Contains(out, "Project 5 Missionbase is watched by Claude (claude), runner on omarchy-m3, listening, since ") {
		t.Fatalf("out = %q", out)
	}
}

func TestProjectWatchSaysWhenNobodyWatchesOrTheWatcherIsQuiet(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/projects/5/watch": fixed(200, `{"project":{"id":5,"name":"Missionbase"},"watch":null}`),
		"GET /api/v1/projects/9/watch": fixed(200, `{"project":{"id":9,"name":"Engage Spot"},"watch":{"agent":{"id":3,"name":"Prime","slug":"prime"},"terminal":"runner","machine":{"id":"core-intel","name":"omarchy-intel"},"listening":false,"since":"2026-11-19T00:00:00Z"}}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "project", "watch", "--project", "5")
	if err != nil || strings.TrimSpace(out) != "Project 5 Missionbase has no watcher" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	out, err = runCapture(t, "project", "watch", "--project", "9")
	if err != nil || !strings.Contains(out, "Project 9 Engage Spot is watched by Prime (prime), runner on omarchy-intel, not heard from") {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestProjectWatchJSONPrintsTheServersJSON(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/projects/5/watch": fixed(200, testWatchFiveJSON),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "project", "watch", "--project", "5", "--json")
	if err != nil || strings.TrimSpace(out) != testWatchFiveJSON {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestProjectWatchShowsAPIErrors(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/projects/9/watch": fixed(404, `{"error":{"code":"not_found","message":"Project not found"}}`),
	})
	setAgentEnv(t, server.URL)

	_, err := runCapture(t, "project", "watch", "--project", "9")
	if err == nil || !strings.Contains(err.Error(), "Project not found (HTTP 404 not_found)") {
		t.Fatalf("err = %v", err)
	}
}

func TestProjectWatchRejectsBadArguments(t *testing.T) {
	setAgentEnv(t, "http://127.0.0.1:1")
	for args, want := range map[string]string{
		"--terminal t1 --project 5": "unknown project watch option \"--terminal\"",
		"--off --project 5":         "unknown project watch option \"--off\"",
		"--project 5 --cwd /tmp":    "only one of --cwd or --project",
		"--project abc":             "--project must be a project id",
		"--project 5 --json x":      "unknown project watch option",
	} {
		_, err := runCapture(t, append([]string{"project", "watch"}, strings.Fields(args)...)...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: err = %v, want %q", args, err, want)
		}
	}

	_, err := runCapture(t, "project", "watch", "--cwd", t.TempDir())
	if code := exitCodeFor(err); code != exitProjectUnresolved {
		t.Fatalf("no project: err = %v, exit code %d", err, code)
	}
}

func TestProjectWatchHelpPrintsTheUsage(t *testing.T) {
	out, err := runCapture(t, "project", "watch", "--help")
	if err != nil || !strings.Contains(out, "usage: missionbase-agent project watch [--cwd DIR | --project ID] [--json]") || !strings.Contains(out, `"watch" config`) {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}
