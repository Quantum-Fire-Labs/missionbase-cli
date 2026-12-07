package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ---- project watch -------------------------------------------------------------
//
// A project's watcher is its orchestrator: the agent the owner's messages go
// to when nobody runs a task. missionbase-runner signs its agents up from the
// `watch` key in its config (PUT /api/v1/projects/:id/watch, terminal
// "runner"). `project watch` shows who watches a project
// (GET /api/v1/projects/:id/watch).

const projectWatchUsage = `usage: missionbase-agent project watch [--cwd DIR | --project ID] [--json]

Shows who watches the project: its orchestrator, the agent the owner's messages go to when nobody
runs a task. An agent run by missionbase-runner watches the projects in its "watch" config.
--json prints the server's JSON.`

type projectWatchResponse struct {
	Project struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"project"`
	Watch *struct {
		Agent struct {
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"agent"`
		Terminal string `json:"terminal"`
		Machine  struct {
			Name string `json:"name"`
		} `json:"machine"`
		Listening bool   `json:"listening"`
		Since     string `json:"since"`
	} `json:"watch"`
}

func projectWatchCommand(args []string) error {
	var pf projectFlags
	jsonOut := false
	for i := 0; i < len(args); i++ {
		if handled, err := pf.parse(args, &i); handled {
			if err != nil {
				return err
			}
			continue
		}
		switch args[i] {
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(projectWatchUsage)
			return nil
		default:
			return fmt.Errorf("unknown project watch option %q\n%s", args[i], projectWatchUsage)
		}
	}
	if err := pf.validate(); err != nil {
		return err
	}
	project, ok, err := resolveProject(pf.project, pf.cwd)
	if err != nil {
		return err
	}
	if !ok {
		return errNoProject()
	}

	body, err := agentDo(http.MethodGet, watchPath(project.ID), nil)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(strings.TrimSpace(string(body)))
		return nil
	}
	var response projectWatchResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("unexpected watch response: %w", err)
	}
	fmt.Println(describeWatch(project.ID, response))
	return nil
}

func watchPath(projectID string) string {
	return "/api/v1/projects/" + url.PathEscape(projectID) + "/watch"
}

// describeWatch reads "Project 5 Missionbase is watched by Claude (claude), runner on omarchy-m3,
// listening, since 2026-11-19 00:00".
func describeWatch(projectID string, response projectWatchResponse) string {
	project := "Project " + projectID
	if response.Project.Name != "" {
		project += " " + response.Project.Name
	}
	w := response.Watch
	if w == nil {
		return project + " has no watcher"
	}
	who := w.Agent.Name
	if w.Agent.Slug != "" {
		if who == "" {
			who = w.Agent.Slug
		} else {
			who += " (" + w.Agent.Slug + ")"
		}
	}
	where := w.Terminal
	if w.Machine.Name != "" {
		where += " on " + w.Machine.Name
	}
	state := "not heard from"
	if w.Listening {
		state = "listening"
	}
	line := fmt.Sprintf("%s is watched by %s, %s, %s", project, who, where, state)
	if w.Since != "" {
		line += ", since " + localTime(w.Since)
	}
	return line
}

// localTime shows an ISO 8601 time as this machine's "2006-01-02 15:04", or as given if it isn't one.
func localTime(value string) string {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return t.Local().Format("2006-01-02 15:04")
}
