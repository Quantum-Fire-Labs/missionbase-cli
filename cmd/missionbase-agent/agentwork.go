package main

// Agent work commands: start/stop work on a task, the attention shortcut, project-scoped
// task listings, the changes feed and the next task. See README "Agent work".

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/config"
	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/httpclient"
	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/statuses"
)

// Exit codes. Everything not listed here exits 1.
const (
	exitConflict          = 3 // HTTP 409, e.g. task start while work runs elsewhere
	exitHCUnavailable     = 4 // hc is missing, failed, or could not resolve the machine/terminal
	exitProjectUnresolved = 5 // no --project, .missionbase/project.json or default project
	exitWaitTimeout       = 6 // task questions --wait timed out with questions still open
)

// exitCodeError carries a specific process exit code to main.
type exitCodeError struct {
	code int
	err  error
}

func (e *exitCodeError) Error() string { return e.err.Error() }
func (e *exitCodeError) Unwrap() error { return e.err }

func withExitCode(code int, err error) error {
	if err == nil {
		return nil
	}
	return &exitCodeError{code: code, err: err}
}

// exitCodeFor maps an error returned by run to a process exit code.
func exitCodeFor(err error) int {
	var coded *exitCodeError
	if errors.As(err, &coded) {
		return coded.code
	}
	var httpErr *httpclient.HTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusConflict {
		return exitConflict
	}
	return 1
}

var validStopReasons = []string{"done", "manual", "reopened", "reassigned", "terminal_gone", "agent_exited"}

// ---- hc ----------------------------------------------------------------------

const hcTimeout = 3 * time.Second

// runHC runs `hc <args>` and returns stdout. Tests replace it.
var runHC = func(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), hcTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hc", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("hc is not installed or not on PATH")
		}
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("hc %s timed out after %s; is the hc server running?", strings.Join(args, " "), hcTimeout)
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("hc %s failed: %s", strings.Join(args, " "), msg)
		}
		return nil, fmt.Errorf("hc %s failed: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

type hcMachine struct {
	ID   string // hc core id
	Name string
}

func hcLocalCore() (hcMachine, error) {
	out, err := runHC("server", "status", "--json")
	if err != nil {
		return hcMachine{}, err
	}
	var status struct {
		Core struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"core"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		return hcMachine{}, fmt.Errorf("could not read `hc server status --json`: %w", err)
	}
	if status.Core.ID == "" {
		return hcMachine{}, fmt.Errorf("`hc server status --json` did not include core.id")
	}
	return hcMachine{ID: status.Core.ID, Name: status.Core.Name}, nil
}

// hcFindMachine resolves a machine as named on this core (`hc machine ls`) to
// its core id. It matches name, host, target, then id.
func hcFindMachine(name string) (hcMachine, error) {
	out, err := runHC("machine", "ls", "--json")
	if err != nil {
		return hcMachine{}, err
	}
	var listing struct {
		Machines []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Host   string `json:"host"`
			Target string `json:"target"`
		} `json:"machines"`
	}
	if err := json.Unmarshal(out, &listing); err != nil {
		return hcMachine{}, fmt.Errorf("could not read `hc machine ls --json`: %w", err)
	}
	for _, field := range []string{"name", "host", "target", "id"} {
		for _, m := range listing.Machines {
			value := map[string]string{"name": m.Name, "host": m.Host, "target": m.Target, "id": m.ID}[field]
			if value != "" && value == name && m.ID != "" {
				display := m.Name
				if display == "" {
					display = name
				}
				return hcMachine{ID: m.ID, Name: display}, nil
			}
		}
	}
	known := make([]string, 0, len(listing.Machines))
	for _, m := range listing.Machines {
		known = append(known, m.Name)
	}
	if len(known) == 0 {
		return hcMachine{}, fmt.Errorf("machine %q is not known to hc (`hc machine ls` lists none)", name)
	}
	return hcMachine{}, fmt.Errorf("machine %q is not known to hc; known machines: %s", name, strings.Join(known, ", "))
}

// resolveWorkTerminal turns --terminal ([machine/]tN) into the core id,
// machine name and terminal to send. Without --terminal it's the T3 Code
// thread this runs in ($T3CODE_THREAD_ID), else $HC_TERMINAL_ID.
func resolveWorkTerminal(spec string) (hcMachine, string, error) {
	machineName, terminal := "", strings.TrimSpace(spec)
	if terminal == "" {
		// A T3 thread wins over $HC_TERMINAL_ID, which T3 inherits when it was
		// started from an hc terminal and which then names someone else's.
		if thread := strings.TrimSpace(os.Getenv("T3CODE_THREAD_ID")); thread != "" {
			return t3ThreadWork(thread)
		}
		terminal = strings.TrimSpace(os.Getenv("HC_TERMINAL_ID"))
		if terminal == "" {
			return hcMachine{}, "", withExitCode(exitHCUnavailable, fmt.Errorf("neither T3CODE_THREAD_ID nor HC_TERMINAL_ID is set; run this in a T3 Code thread or pass --terminal [machine/]tN"))
		}
	} else if i := strings.LastIndex(terminal, "/"); i >= 0 {
		machineName, terminal = strings.TrimSpace(terminal[:i]), strings.TrimSpace(terminal[i+1:])
		if machineName == "" {
			return hcMachine{}, "", fmt.Errorf("--terminal %q: machine name is empty; use [machine/]tN", spec)
		}
	}
	if terminal == "" || strings.ContainsAny(terminal, " \t/") {
		return hcMachine{}, "", fmt.Errorf("--terminal %q is not a terminal address like t7 or machine/t7", spec)
	}
	if len(terminal) > 100 {
		return hcMachine{}, "", fmt.Errorf("terminal address is longer than 100 characters")
	}

	local, err := hcLocalCore()
	if err != nil {
		return hcMachine{}, "", withExitCode(exitHCUnavailable, fmt.Errorf("hc is needed to find this machine: %w", err))
	}
	if machineName == "" || machineName == local.Name || machineName == local.ID {
		return local, terminal, nil
	}
	machine, err := hcFindMachine(machineName)
	if err != nil {
		return hcMachine{}, "", withExitCode(exitHCUnavailable, err)
	}
	return machine, terminal, nil
}

// maxTerminalLength is the server's limit on the terminal it records.
const maxTerminalLength = 100

// t3ThreadWork is where work runs in a T3 Code thread: this machine, named by
// its host name, and the thread id in place of a terminal. No hc is needed.
func t3ThreadWork(thread string) (hcMachine, string, error) {
	thread = t3ThreadTerminal(thread)
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		return hcMachine{}, "", fmt.Errorf("could not read this machine's host name: %v", err)
	}
	host = strings.TrimSpace(host)
	return hcMachine{ID: host, Name: host}, thread, nil
}

// t3ThreadTerminal fits a thread id into the server's terminal limit. Delegated
// threads have ids of about 110 characters, so a longer id keeps its start and
// ends with a hash of the whole id: the same thread always gets the same value.
func t3ThreadTerminal(thread string) string {
	if len(thread) <= maxTerminalLength {
		return thread
	}
	sum := sha256.Sum256([]byte(thread))
	suffix := "~" + hex.EncodeToString(sum[:])[:16]
	return thread[:maxTerminalLength-len(suffix)] + suffix
}

// ---- project resolution --------------------------------------------------------

type resolvedProject struct {
	ID     string
	Name   string
	Source string // flag | project_file | default
	Path   string
}

// MarshalJSON writes project_id and project_name.
func (p resolvedProject) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		ProjectID   string `json:"project_id"`
		ProjectName string `json:"project_name,omitempty"`
		Source      string `json:"source"`
		Path        string `json:"path,omitempty"`
	}{p.ID, p.Name, p.Source, p.Path})
}

const projectFileName = ".missionbase/project.json"

// resolveProject applies --project, then the nearest .missionbase/project.json
// from --cwd (or the current folder), then the machine's default project.
// ok is false when nothing resolves.
func resolveProject(projectFlag, cwdFlag string) (resolvedProject, bool, error) {
	if projectFlag != "" {
		if !isPositiveInteger(projectFlag) {
			return resolvedProject{}, false, fmt.Errorf("--project must be a project id, got %q", projectFlag)
		}
		return resolvedProject{ID: projectFlag, Source: "flag"}, true, nil
	}

	dir := cwdFlag
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			return resolvedProject{}, false, err
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return resolvedProject{}, false, err
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return resolvedProject{}, false, fmt.Errorf("--cwd %q is not a directory", cwdFlag)
	}
	for {
		path := filepath.Join(dir, projectFileName)
		if data, err := os.ReadFile(path); err == nil {
			project, err := parseProjectFile(path, data)
			return project, err == nil, err
		} else if !errors.Is(err, os.ErrNotExist) {
			return resolvedProject{}, false, fmt.Errorf("read %s: %w", path, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	cfg, err := config.LoadAgent()
	if err != nil {
		return resolvedProject{}, false, err
	}
	if cfg.DefaultProject != "" {
		return resolvedProject{ID: cfg.DefaultProject, Source: "default", Path: config.CredentialsPath("missionbase-agent")}, true, nil
	}
	return resolvedProject{}, false, nil
}

// parseProjectFile reads project_id and project_name.
func parseProjectFile(path string, data []byte) (resolvedProject, error) {
	var file struct {
		ProjectID   json.RawMessage `json:"project_id"`
		ProjectName string          `json:"project_name"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return resolvedProject{}, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	id, name := file.ProjectID, file.ProjectName
	projectID := strings.Trim(strings.TrimSpace(string(id)), `"`)
	if !isPositiveInteger(projectID) {
		return resolvedProject{}, fmt.Errorf("%s has no valid project_id", path)
	}
	return resolvedProject{ID: projectID, Name: name, Source: "project_file", Path: path}, nil
}

// projectLinkKeys are the keys project link writes, in the order it writes
// them.
var projectLinkKeys = []string{"project_id", "project_name"}

// retiredLinkKeys were written by older CLIs. Link and unlink delete them.
var retiredLinkKeys = []string{"team_id", "team_name"}

// linkDir is where a folder's project link lives: the root of the git
// repository or worktree containing dir (the nearest folder with a .git
// entry), or dir itself outside git.
func linkDir(dir string) string {
	for d := dir; ; {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return dir
		}
		d = parent
	}
}

// readProjectLinkFile reads path's keys. exists is false when there is no file.
func readProjectLinkFile(path string) (keys map[string]json.RawMessage, exists bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, false, nil
	} else if err != nil {
		return nil, true, fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &keys); err != nil || keys == nil {
		return nil, true, fmt.Errorf("%s is not a JSON object", path)
	}
	return keys, true, nil
}

// writeProjectLinkFile writes the link keys in projectLinkKeys order, then any
// other keys sorted by name, so the file reads the same on every machine.
func writeProjectLinkFile(path string, keys map[string]json.RawMessage) error {
	var others []string
	for key := range keys {
		if !contains(projectLinkKeys, key) {
			others = append(others, key)
		}
	}
	sort.Strings(others)
	var buf bytes.Buffer
	buf.WriteString("{")
	n := 0
	for _, key := range append(append([]string{}, projectLinkKeys...), others...) {
		raw, ok := keys[key]
		if !ok {
			continue
		}
		var value bytes.Buffer
		if err := json.Indent(&value, raw, "  ", "  "); err != nil {
			return err
		}
		if n > 0 {
			buf.WriteString(",")
		}
		name, _ := json.Marshal(key)
		fmt.Fprintf(&buf, "\n  %s: %s", name, value.Bytes())
		n++
	}
	buf.WriteString("\n}\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func isPositiveInteger(value string) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && n > 0
}

func errNoProject() error {
	return withExitCode(exitProjectUnresolved, fmt.Errorf("no project here: pass --project ID, add %s, or set a machine default with `missionbase-agent project default ID` (or use --all)", projectFileName))
}

// projectFlags parses --project and --cwd, which are mutually exclusive.
type projectFlags struct {
	project string
	cwd     string
}

func (p *projectFlags) parse(args []string, i *int) (bool, error) {
	switch args[*i] {
	case "--project", "--project-id":
		if *i+1 >= len(args) || strings.TrimSpace(args[*i+1]) == "" {
			return true, fmt.Errorf("%s requires a project id", args[*i])
		}
		p.project = strings.TrimSpace(args[*i+1])
		*i++
		return true, nil
	case "--cwd":
		if *i+1 >= len(args) || strings.TrimSpace(args[*i+1]) == "" {
			return true, fmt.Errorf("--cwd requires a directory")
		}
		p.cwd = args[*i+1]
		*i++
		return true, nil
	}
	return false, nil
}

func (p projectFlags) validate() error {
	if p.project != "" && p.cwd != "" {
		return fmt.Errorf("use only one of --cwd or --project")
	}
	return nil
}

// ---- payloads ----------------------------------------------------------------

type workActor struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type workRunning struct {
	Agent       workActor `json:"agent"`
	MachineID   string    `json:"machine_id"`
	MachineName string    `json:"machine_name"`
	Terminal    string    `json:"terminal"`
	Since       string    `json:"since"`
	Stale       bool      `json:"stale"`
	Reason      string    `json:"reason"`
}

type taskProject struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Flow: "simple" or "software", the statuses the project uses (#709).
	Flow string `json:"flow"`
}

type workTask struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	StatusLabel string `json:"status_label"`
	// PlanningMode: "questions" (the default) or "session" (#346).
	PlanningMode string       `json:"planning_mode"`
	Project      *taskProject `json:"project"`
	Assignees    []workActor  `json:"assignees"`
	Running      *workRunning `json:"running"`
	LiveStatus   *struct {
		Worker string `json:"worker"`
		State  string `json:"state"`
	} `json:"live_status"`
	NeedsYou  bool `json:"needs_you"`
	Attention *struct {
		Reason *string `json:"reason"`
	} `json:"attention"`
	Questions *struct {
		OpenCount int `json:"open_count"`
	} `json:"questions"`
}

// needsYou: the task waits on its owner (open questions or a permission
// prompt). Servers before needs_you only sent attention.
func (t workTask) project() *taskProject {
	return t.Project
}

func (t workTask) needsYou() bool {
	return t.NeedsYou || t.Attention != nil
}

// openQuestions is "N questions" when the task has open questions, else "".
func (t workTask) openQuestions() string {
	if t.Questions == nil || t.Questions.OpenCount <= 0 {
		return ""
	}
	return plural(t.Questions.OpenCount, "question")
}

// label is the status label, with "· session with me" in session mode.
func (t workTask) label() string {
	label := t.Status
	if t.StatusLabel != "" {
		label = t.StatusLabel
	}
	if t.session() {
		label += " · session with me"
	}
	return label
}

// session: the owner plans this task one-on-one with the agent (planning mode "session").
func (t workTask) session() bool {
	return t.PlanningMode == statuses.PlanningSession
}

// sessionNote tells the agent how to plan a session-mode task.
const sessionNote = "Session mode: plan it one-on-one with the owner in your T3 thread. Don't ask Questions. " +
	"Post a short opening on the task (your understanding, the main open decisions, your recommendation), then wait for the owner in the thread."

func (r workRunning) chip() string {
	who := r.Agent.Slug
	if who == "" {
		who = r.Agent.Name
	}
	where := r.MachineName
	if where == "" {
		where = r.MachineID
	}
	chip := strings.TrimSpace(who + " · " + where + " " + r.Terminal)
	if r.Stale {
		chip += " (stale)"
	}
	return chip
}

// rawTask keeps the server's task object verbatim for --json output while
// decoding the fields the CLI needs.
type rawTask struct {
	raw  json.RawMessage
	task workTask
}

func decodeRawTasks(items []json.RawMessage) ([]rawTask, error) {
	out := make([]rawTask, 0, len(items))
	for _, item := range items {
		var t workTask
		if err := json.Unmarshal(item, &t); err != nil {
			return nil, fmt.Errorf("unexpected task payload: %w", err)
		}
		out = append(out, rawTask{raw: item, task: t})
	}
	return out, nil
}

func rawMessages(tasks []rawTask) []json.RawMessage {
	out := make([]json.RawMessage, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, t.raw)
	}
	return out
}

func printJSON(value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func printTaskTable(tasks []rawTask, showProject bool) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, rt := range tasks {
		t := rt.task
		columns := []string{"#" + strconv.FormatInt(t.ID, 10), t.label()}
		if showProject {
			name := ""
			if project := t.project(); project != nil {
				name = project.Name
			}
			columns = append(columns, name)
		}
		columns = append(columns, t.Title)
		var extra []string
		if t.Running != nil {
			extra = append(extra, "["+t.Running.chip()+"]")
		}
		if t.LiveStatus != nil && t.LiveStatus.State == "permission" {
			extra = append(extra, "needs permission ("+t.LiveStatus.Worker+")")
		}
		if t.needsYou() {
			mark := "needs you"
			if t.Attention != nil && t.Attention.Reason != nil {
				mark += ": " + oneLine(*t.Attention.Reason, 80)
			}
			extra = append(extra, mark)
		}
		if questions := t.openQuestions(); questions != "" {
			extra = append(extra, questions)
		}
		columns = append(columns, strings.Join(extra, " "))
		fmt.Fprintln(w, strings.TrimRight(strings.Join(columns, "\t"), "\t"))
	}
	_ = w.Flush()
}

func oneLine(value string, max int) string {
	value = strings.Join(strings.Fields(value), " ")
	if len([]rune(value)) > max {
		return string([]rune(value)[:max-1]) + "…"
	}
	return value
}

// apiErrorMessage extracts error.message from an API error, if present.
func apiErrorMessage(err error) (*httpclient.HTTPError, string) {
	var httpErr *httpclient.HTTPError
	if !errors.As(err, &httpErr) {
		return nil, ""
	}
	var envelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(httpErr.Body, &envelope)
	return httpErr, envelope.Error.Message
}

// agentDo sends an agent-acting request (slug required) and returns the body.
func agentDo(method, path string, payload any) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	if cfg.AgentSlug == "" {
		return nil, fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
	}
	var body []byte
	if payload != nil {
		if body, err = json.Marshal(payload); err != nil {
			return nil, err
		}
	}
	response, err := httpclient.New(cfg).Do(method, path, body)
	if err != nil {
		return nil, readableAPIError(err)
	}
	return response, nil
}

// agentDoAs sends an agent-acting request as the agent with that slug (the configured one when empty).
func agentDoAs(slug, method, path string, payload any) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	if slug != "" {
		cfg.AgentSlug = slug
	}
	if cfg.AgentSlug == "" {
		return nil, fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
	}
	var body []byte
	if payload != nil {
		if body, err = json.Marshal(payload); err != nil {
			return nil, err
		}
	}
	response, err := httpclient.New(cfg).Do(method, path, body)
	if err != nil {
		return nil, readableAPIError(err)
	}
	return response, nil
}

// apiError shows an API error envelope as "message (HTTP 422 task_closed)"
// instead of the raw response body. It wraps the HTTPError, so exit codes
// and errors.As keep working.
type apiError struct {
	httpErr *httpclient.HTTPError
	message string
	code    string
	details []string // error.details when it is a list of messages
}

func (e *apiError) Error() string {
	detail := fmt.Sprintf("HTTP %d", e.httpErr.StatusCode)
	if e.code != "" {
		detail += " " + e.code
	}
	text := fmt.Sprintf("%s (%s)", e.message, detail)
	for _, d := range e.details {
		text += "\n  " + d
	}
	return text
}

func (e *apiError) Unwrap() error { return e.httpErr }

func readableAPIError(err error) error {
	var httpErr *httpclient.HTTPError
	if !errors.As(err, &httpErr) {
		return err
	}
	var envelope struct {
		Error struct {
			Code    string          `json:"code"`
			Message string          `json:"message"`
			Details json.RawMessage `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(httpErr.Body, &envelope) != nil || envelope.Error.Message == "" {
		return err // not the standard envelope; keep the raw body
	}
	var details []string
	_ = json.Unmarshal(envelope.Error.Details, &details) // only a list of messages; objects are ignored
	return &apiError{httpErr: httpErr, message: envelope.Error.Message, code: envelope.Error.Code, details: details}
}

func taskPath(taskID, suffix string) (string, error) {
	taskID = strings.TrimSpace(taskID)
	if !isPositiveInteger(taskID) {
		return "", fmt.Errorf("task id must be a number, got %q", taskID)
	}
	return "/api/v1/tasks/" + taskID + suffix, nil
}

// ---- task start / stop -----------------------------------------------------------

const taskStartUsage = "usage: missionbase-agent task start <task-id> [--terminal [machine/]tN] [--force] [--json]"

func taskStart(args []string) error {
	taskID, terminalSpec, force, jsonOut := "", "", false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--terminal":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--terminal requires a value like t7 or machine/t7")
			}
			terminalSpec = args[i+1]
			i++
		case "--force":
			force = true
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(taskStartUsage)
			return nil
		default:
			if strings.HasPrefix(args[i], "-") || taskID != "" {
				return fmt.Errorf("unknown task start option %q\n%s", args[i], taskStartUsage)
			}
			taskID = args[i]
		}
	}
	if taskID == "" {
		return fmt.Errorf("%s", taskStartUsage)
	}
	if _, err := taskPath(taskID, "/work"); err != nil {
		return err
	}
	machine, terminal, err := resolveWorkTerminal(terminalSpec)
	if err != nil {
		return err
	}
	body, err := startWork(taskID, machine, terminal, force, jsonOut)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(string(body))
		return nil
	}

	var response struct {
		Task    workTask      `json:"task"`
		Stopped []workRunning `json:"stopped"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("unexpected task start response: %w", err)
	}
	fmt.Printf("Started #%d %q (%s) on %s %s\n", response.Task.ID, response.Task.Title, response.Task.label(), machine.Name, terminal)
	for _, stopped := range response.Stopped {
		fmt.Printf("Took over from %s\n", stopped.chip())
	}
	if response.Task.session() {
		fmt.Println(sessionNote)
	}
	return nil
}

// startWork starts the acting agent's work on a task at a resolved terminal
// (POST /api/v1/tasks/:id/work) and returns the response body. A 409 becomes
// the conflict error (exit 3); with jsonOut its body is printed first.
func startWork(taskID string, machine hcMachine, terminal string, force, jsonOut bool) ([]byte, error) {
	path, err := taskPath(taskID, "/work")
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"machine_id": machine.ID, "machine_name": machine.Name, "terminal": terminal}
	if force {
		payload["force"] = true
	}
	body, err := agentDo(http.MethodPost, path, payload)
	if err != nil {
		if httpErr, _ := apiErrorMessage(err); httpErr != nil && httpErr.StatusCode == http.StatusConflict {
			return nil, startConflict(taskID, httpErr, jsonOut)
		}
		return nil, err
	}
	return body, nil
}

func startConflict(taskID string, httpErr *httpclient.HTTPError, jsonOut bool) error {
	var envelope struct {
		Error struct {
			Message string `json:"message"`
			Details struct {
				Running []workRunning `json:"running"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(httpErr.Body, &envelope)
	if jsonOut {
		fmt.Println(strings.TrimSpace(string(httpErr.Body)))
	}
	message := envelope.Error.Message
	if message == "" {
		message = "work on this task is already running elsewhere"
	}
	lines := []string{fmt.Sprintf("task %s: %s", taskID, message)}
	for _, running := range envelope.Error.Details.Running {
		line := "  running: " + running.chip()
		if running.Since != "" {
			line += " since " + running.Since
		}
		lines = append(lines, line)
	}
	lines = append(lines, "  pass --force to take it over")
	return withExitCode(exitConflict, errors.New(strings.Join(lines, "\n")))
}

const taskStopUsage = "usage: missionbase-agent task stop <task-id> [--reason done|manual|reopened|reassigned|terminal_gone|agent_exited] [--json]"

func taskStop(args []string) error {
	taskID, reason, jsonOut := "", "manual", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--reason":
			if i+1 >= len(args) {
				return fmt.Errorf("--reason requires a value: %s", strings.Join(validStopReasons, ", "))
			}
			reason = args[i+1]
			i++
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(taskStopUsage)
			return nil
		default:
			if strings.HasPrefix(args[i], "-") || taskID != "" {
				return fmt.Errorf("unknown task stop option %q\n%s", args[i], taskStopUsage)
			}
			taskID = args[i]
		}
	}
	if taskID == "" {
		return fmt.Errorf("%s", taskStopUsage)
	}
	if !contains(validStopReasons, reason) {
		return fmt.Errorf("--reason must be one of: %s", strings.Join(validStopReasons, ", "))
	}
	path, err := taskPath(taskID, "/work")
	if err != nil {
		return err
	}
	body, err := agentDo(http.MethodDelete, path, map[string]string{"reason": reason})
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(string(body))
		return nil
	}
	var response struct {
		Task    workTask      `json:"task"`
		Stopped []workRunning `json:"stopped"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("unexpected task stop response: %w", err)
	}
	if len(response.Stopped) == 0 {
		fmt.Printf("Nothing of yours was running on #%s\n", taskID)
		return nil
	}
	for _, stopped := range response.Stopped {
		where := stopped.MachineName
		if where == "" {
			where = stopped.MachineID
		}
		fmt.Printf("Stopped #%s on %s %s (%s)\n", taskID, where, stopped.Terminal, reason)
	}
	return nil
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

// ---- task attention -------------------------------------------------------------

const taskAttentionUsage = `usage: missionbase-agent task attention <task-id> "reason" [--json]
       missionbase-agent task attention <task-id> --body-file PATH [--json]
       missionbase-agent task attention clear <task-id> [--json]`

func taskAttention(args []string) error {
	clear := len(args) > 0 && args[0] == "clear"
	if clear {
		args = args[1:]
	}
	taskID, reason, reasonSet, jsonOut := "", "", false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(taskAttentionUsage)
			return nil
		case "--body-file", "--reason-file":
			if clear {
				return fmt.Errorf("%s is not used with task attention clear", args[i])
			}
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			reason, reasonSet = body, true
			i++
		default:
			switch {
			case strings.HasPrefix(args[i], "-") && args[i] != "-":
				return fmt.Errorf("unknown task attention option %q\n%s", args[i], taskAttentionUsage)
			case taskID == "":
				taskID = args[i]
			case !clear && !reasonSet:
				reason, reasonSet = args[i], true
			default:
				return fmt.Errorf("unexpected argument %q\n%s", args[i], taskAttentionUsage)
			}
		}
	}
	if taskID == "" {
		return fmt.Errorf("%s", taskAttentionUsage)
	}
	path, err := taskPath(taskID, "/attention")
	if err != nil {
		return err
	}

	var body []byte
	if clear {
		body, err = agentDo(http.MethodDelete, path, nil)
	} else {
		reason = strings.TrimSpace(normalizeAgentAuthoredBody(reason))
		if reason == "" {
			return fmt.Errorf("a reason is required: task attention <task-id> \"reason\" (it is asked as a question for the task's owner to answer)")
		}
		body, err = agentDo(http.MethodPost, path, map[string]string{"reason": reason})
	}
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(string(body))
		return nil
	}
	var response struct {
		Task workTask `json:"task"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("unexpected task attention response: %w", err)
	}
	if clear {
		fmt.Printf("#%d %q: open questions dismissed (%s)\n", response.Task.ID, response.Task.Title, response.Task.label())
	} else {
		fmt.Printf("#%d %q needs you: %s (%s)\n", response.Task.ID, response.Task.Title, oneLine(reason, 120), response.Task.label())
	}
	return nil
}

// ---- tasks ls ---------------------------------------------------------------------

const tasksLsUsage = "usage: missionbase-agent tasks ls [--all] [--status open|done|canceled|all|STATUS[,STATUS]] [--needs-you] [--cwd DIR | --project ID] [--json]"

const maxPages = 1000

func tasksLs(args []string) error {
	var pf projectFlags
	all, status, jsonOut, needsYou := false, "", false, false
	for i := 0; i < len(args); i++ {
		if handled, err := pf.parse(args, &i); handled {
			if err != nil {
				return err
			}
			continue
		}
		switch args[i] {
		case "--all", "-a":
			all = true
		case "--status":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--status requires a value")
			}
			status = strings.TrimSpace(args[i+1])
			if err := statuses.RefuseFilter(status, "--needs-you"); err != nil {
				return err
			}
			i++
		case "--needs-you":
			needsYou = true
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(tasksLsUsage)
			return nil
		default:
			return fmt.Errorf("unknown tasks ls option %q\n%s", args[i], tasksLsUsage)
		}
	}
	if err := pf.validate(); err != nil {
		return err
	}
	if all && (pf.project != "" || pf.cwd != "") {
		return fmt.Errorf("use --all or --cwd/--project, not both")
	}
	query := statusQuery(status)
	if needsYou {
		query.Set("needs_you", "true")
	}
	var project resolvedProject
	if !all {
		var ok bool
		var err error
		if project, ok, err = resolveProject(pf.project, pf.cwd); err != nil {
			return err
		}
		if !ok {
			return errNoProject()
		}
		query.Set("project_ids", project.ID)
	}
	tasks, cursor, err := fetchAccessibleTasks(query)
	if err != nil {
		return err
	}
	// cursor is null only if the server sent none.
	var cursorValue any
	if cursor != "" {
		cursorValue = cursor
	}

	if all {
		if jsonOut {
			return printJSON(map[string]any{"project": nil, "tasks": rawMessages(tasks), "cursor": cursorValue})
		}
		fmt.Printf("All projects (%d tasks)\n", len(tasks))
		printTaskTable(tasks, true)
		return nil
	}
	if jsonOut {
		return printJSON(map[string]any{"project": project, "tasks": rawMessages(tasks), "cursor": cursorValue})
	}
	name, flow := project.Name, ""
	if len(tasks) > 0 && tasks[0].task.project() != nil {
		if name == "" {
			name = tasks[0].task.project().Name
		}
		flow = tasks[0].task.project().Flow
	}
	if name == "" {
		name = "Project " + project.ID
	}
	details := fmt.Sprintf("%d tasks", len(tasks))
	if flow != "" {
		details += ", " + flow + " flow"
	}
	fmt.Printf("%s (%s, %s)\n", name, details, projectSourceLabel(project))
	printTaskTable(tasks, false)
	return nil
}

func projectSourceLabel(p resolvedProject) string {
	switch p.Source {
	case "flag":
		return "from --project"
	case "project_file":
		return "from " + p.Path
	default:
		return "machine default"
	}
}

// statusQuery maps --status to task list filters. Categories and "all" use
// status_category; anything else is passed through as status keys, which the
// server validates (so new statuses need no CLI change). No filter means open.
func statusQuery(status string) url.Values {
	query := url.Values{}
	switch status {
	case "":
	case "all":
		query.Set("status_category", "open,done,canceled")
	case "open", "done", "canceled":
		query.Set("status_category", status)
	default:
		query.Set("status", status)
	}
	return query
}

// fetchAccessibleTasks reads every page of GET /api/v1/tasks/accessible, which
// is already in project, status and project_position order. It also returns the
// first page's meta.cursor: a changes-feed cursor taken before that page was
// read, so `tasks changes --since` from it misses nothing changed while paging.
func fetchAccessibleTasks(query url.Values) ([]rawTask, string, error) {
	var all []rawTask
	cursor := ""
	query.Set("per_page", "500")
	for page := 1; page <= maxPages; page++ {
		query.Set("page", strconv.Itoa(page))
		body, err := agentDo(http.MethodGet, withQuery("/api/v1/tasks/accessible", query), nil)
		if err != nil {
			return nil, "", err
		}
		var response struct {
			Tasks []json.RawMessage `json:"tasks"`
			Meta  struct {
				HasMore bool   `json:"has_more"`
				Cursor  string `json:"cursor"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, "", fmt.Errorf("unexpected accessible tasks response: %w", err)
		}
		tasks, err := decodeRawTasks(response.Tasks)
		if err != nil {
			return nil, "", err
		}
		if page == 1 {
			cursor = response.Meta.Cursor // the earliest; later pages' cursors could skip changes
		}
		all = append(all, tasks...)
		if !response.Meta.HasMore || len(response.Tasks) == 0 {
			break
		}
	}
	return all, cursor, nil
}

// ---- tasks changes ----------------------------------------------------------------

const tasksChangesUsage = "usage: missionbase-agent tasks changes [--since CURSOR] [--project ID[,ID]] [--json]"

type changesFeed struct {
	tasks   []rawTask
	deleted []int64
	cursor  string
}

func tasksChanges(args []string) error {
	since, projectIDs, jsonOut := "", "", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--since":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--since requires a cursor (from a previous tasks changes)")
			}
			since = strings.TrimSpace(args[i+1])
			i++
		case "--project":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("%s requires a project id", args[i])
			}
			for _, id := range strings.Split(args[i+1], ",") {
				if !isPositiveInteger(strings.TrimSpace(id)) {
					return fmt.Errorf("%s must be project ids separated by commas, got %q", args[i], args[i+1])
				}
			}
			projectIDs = strings.ReplaceAll(args[i+1], " ", "")
			i++
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(tasksChangesUsage)
			return nil
		default:
			return fmt.Errorf("unknown tasks changes option %q\n%s", args[i], tasksChangesUsage)
		}
	}
	feed, err := fetchChanges(since, projectIDs)
	if err != nil {
		return err
	}
	if jsonOut {
		deleted := feed.deleted
		if deleted == nil {
			deleted = []int64{}
		}
		return printJSON(map[string]any{"tasks": rawMessages(feed.tasks), "deleted_task_ids": deleted, "cursor": feed.cursor})
	}
	fmt.Printf("%d changed, %d deleted\n", len(feed.tasks), len(feed.deleted))
	printTaskTable(feed.tasks, true)
	for _, id := range feed.deleted {
		fmt.Printf("#%d\tdeleted\n", id)
	}
	fmt.Printf("cursor: %s\n", feed.cursor)
	return nil
}

// fetchChanges follows the changes feed until has_more is false. Tasks are
// deduped by id (the latest copy wins, in feed order) and tasks reported as
// deleted are dropped.
func fetchChanges(since, projectIDs string) (changesFeed, error) {
	var feed changesFeed
	index := map[int64]int{}
	deleted := map[int64]bool{}
	cursor := since
	for page := 0; page < maxPages; page++ {
		requested := cursor
		query := url.Values{}
		if cursor != "" {
			query.Set("since", cursor)
		}
		if projectIDs != "" {
			query.Set("project_ids", projectIDs)
		}
		query.Set("limit", "500")
		body, err := agentDo(http.MethodGet, withQuery("/api/v1/tasks/changes", query), nil)
		if err != nil {
			return feed, err
		}
		var response struct {
			Tasks          []json.RawMessage `json:"tasks"`
			DeletedTaskIDs []int64           `json:"deleted_task_ids"`
			Cursor         string            `json:"cursor"`
			HasMore        bool              `json:"has_more"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return feed, fmt.Errorf("unexpected changes response: %w", err)
		}
		tasks, err := decodeRawTasks(response.Tasks)
		if err != nil {
			return feed, err
		}
		for _, rt := range tasks {
			if i, seen := index[rt.task.ID]; seen {
				feed.tasks[i] = rt
				continue
			}
			index[rt.task.ID] = len(feed.tasks)
			feed.tasks = append(feed.tasks, rt)
		}
		for _, id := range response.DeletedTaskIDs {
			if !deleted[id] {
				deleted[id] = true
				feed.deleted = append(feed.deleted, id)
			}
		}
		if response.Cursor != "" {
			cursor = response.Cursor
		}
		// Stop when the server says so, or if a page makes no progress.
		if !response.HasMore || (cursor == requested && len(response.Tasks) == 0 && len(response.DeletedTaskIDs) == 0) {
			break
		}
	}
	if len(deleted) > 0 {
		kept := feed.tasks[:0]
		for _, rt := range feed.tasks {
			if !deleted[rt.task.ID] {
				kept = append(kept, rt)
			}
		}
		feed.tasks = kept
	}
	feed.cursor = cursor
	return feed, nil
}

// ---- task next ----------------------------------------------------------------------

const taskNextUsage = "usage: missionbase-agent task next [--cwd DIR | --project ID] [--json]"

// taskNext asks the server for the next task: in the resolved project,
// GET /api/v1/projects/:id/tasks/next (the first To Do task by position that is
// unassigned or yours and not running); with no project, this agent's next
// assigned task from GET /api/v1/agent/work.
func taskNext(args []string) error {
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
			fmt.Println(taskNextUsage)
			return nil
		default:
			return fmt.Errorf("unknown task next option %q\n%s", args[i], taskNextUsage)
		}
	}
	if err := pf.validate(); err != nil {
		return err
	}
	project, ok, err := resolveProject(pf.project, pf.cwd)
	if err != nil {
		return err
	}

	path := "/api/v1/agent/work"
	if ok {
		path = "/api/v1/projects/" + url.PathEscape(project.ID) + "/tasks/next"
	}
	next, err := fetchNext(path)
	if err != nil {
		return err
	}

	if jsonOut {
		var projectValue any
		if ok {
			projectValue = project
		}
		var taskValue any
		if next != nil {
			taskValue = next.raw
		}
		return printJSON(map[string]any{"has_work": next != nil, "task": taskValue, "project": projectValue})
	}
	if next == nil {
		if ok {
			fmt.Println("No work here: no To Do task that is unassigned or yours and not already running.")
		} else {
			fmt.Println("No work assigned to you.")
		}
		return nil
	}
	state := next.task.label()
	if questions := next.task.openQuestions(); questions != "" {
		state += ", " + questions
	}
	fmt.Printf("#%d %q (%s)\n", next.task.ID, next.task.Title, state)
	fmt.Printf("Start it with: missionbase-agent task start %d\n", next.task.ID)
	if next.task.session() {
		fmt.Println("Session mode: the owner plans it with you one-on-one in your T3 thread.")
	}
	return nil
}

// fetchNext reads a {has_work, task} response.
func fetchNext(path string) (*rawTask, error) {
	body, err := agentDo(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var response struct {
		Task json.RawMessage `json:"task"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("unexpected next task response: %w", err)
	}
	if len(response.Task) == 0 || string(response.Task) == "null" {
		return nil, nil
	}
	tasks, err := decodeRawTasks([]json.RawMessage{response.Task})
	if err != nil {
		return nil, err
	}
	return &tasks[0], nil
}

// ---- project ---------------------------------------------------------------------------

const projectUsage = `usage: missionbase-agent project [show] [--cwd DIR | --project ID] [--json]
       missionbase-agent project link ID [--cwd DIR] [--force] [--json]
       missionbase-agent project unlink [--cwd DIR] [--json]
       missionbase-agent project default [ID | --clear]
       missionbase-agent project watch [--terminal tN | --off] [--cwd DIR | --project ID] [--json]
       missionbase-agent project chat show [ID] [--limit N] [--json]
       missionbase-agent project chat reply [ID] --body-file PATH [--json]`

func projectCommand(args []string) error {
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(projectUsage)
		return nil
	}
	if len(args) > 0 && args[0] == "default" {
		return projectDefault(args[1:])
	}
	if len(args) > 0 && args[0] == "link" {
		return projectLink(args[1:])
	}
	if len(args) > 0 && args[0] == "unlink" {
		return projectUnlink(args[1:])
	}
	if len(args) > 0 && args[0] == "watch" {
		return projectWatchCommand(args[1:])
	}
	if len(args) > 0 && args[0] == "chat" {
		return projectChatCommand(args[1:])
	}
	if len(args) > 0 && args[0] == "show" {
		args = args[1:]
	}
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
		default:
			return fmt.Errorf("unknown project option %q\n%s", args[i], projectUsage)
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
		if jsonOut {
			_ = printJSON(map[string]any{"project": nil})
		}
		return errNoProject()
	}
	if jsonOut {
		return printJSON(map[string]any{"project": project})
	}
	name := ""
	if project.Name != "" {
		name = " " + project.Name
	}
	fmt.Printf("Project %s%s (%s)\n", project.ID, name, projectSourceLabel(project))
	return nil
}

// linkTarget returns the folder whose link project link and unlink change: the git root above --cwd (or the current folder),
// or the folder itself outside git.
func linkTarget(cwd string) (string, error) {
	dir := cwd
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			return "", err
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("--cwd %q is not a directory", cwd)
	}
	return linkDir(dir), nil
}

// projectLink writes .missionbase/project.json at the git root above --cwd
// (or the current folder) for a project the agent can reach, with its name
// from the server. It keeps other keys in the file and refuses to
// replace a link to a different project without --force. It doesn't commit.
func projectLink(args []string) error {
	id, cwd, force, jsonOut := "", "", false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--cwd":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--cwd requires a directory")
			}
			cwd = args[i+1]
			i++
		case "--force":
			force = true
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(projectUsage)
			return nil
		default:
			if id != "" || !isPositiveInteger(args[i]) {
				return fmt.Errorf("%s", projectUsage)
			}
			id = args[i]
		}
	}
	if id == "" {
		return fmt.Errorf("%s", projectUsage)
	}
	dir, err := linkTarget(cwd)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, projectFileName)
	keys, exists, err := readProjectLinkFile(path)
	if err != nil {
		if !force {
			return fmt.Errorf("%w; pass --force to replace it", err)
		}
		keys = map[string]json.RawMessage{}
	} else if exists && !force {
		data, _ := os.ReadFile(path)
		if current, err := parseProjectFile(path, data); err == nil && current.ID != id {
			name := ""
			if current.Name != "" {
				name = " " + current.Name
			}
			return fmt.Errorf("%s already links project %s%s; pass --force to link project %s instead", path, current.ID, name, id)
		}
	}

	project, err := fetchProject(id)
	if err != nil {
		return fmt.Errorf("can't link project %s: %w", id, err)
	}

	for _, key := range retiredLinkKeys {
		delete(keys, key)
	}
	keys["project_id"] = mustJSON(project.ID)
	keys["project_name"] = mustJSON(project.Name)
	if err := writeProjectLinkFile(path, keys); err != nil {
		return err
	}

	if jsonOut {
		return printJSON(map[string]any{"project": resolvedProject{ID: strconv.FormatInt(project.ID, 10), Name: project.Name, Source: "project_file", Path: path}})
	}
	flow := ""
	if project.Flow != "" {
		flow = " (" + project.Flow + " flow)"
	}
	fmt.Printf("Linked %s to project %d %s%s\n", path, project.ID, project.Name, flow)
	return nil
}

func mustJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

// projectUnlink removes the link written by project link at the git root
// above --cwd (or the current folder). Other keys in the file are kept; the
// file, and an empty .missionbase folder, are removed when nothing is left.
func projectUnlink(args []string) error {
	cwd, jsonOut := "", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--cwd":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--cwd requires a directory")
			}
			cwd = args[i+1]
			i++
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(projectUsage)
			return nil
		default:
			return fmt.Errorf("unknown project unlink option %q\n%s", args[i], projectUsage)
		}
	}
	dir, err := linkTarget(cwd)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, projectFileName)
	keys, exists, err := readProjectLinkFile(path)
	if err != nil {
		return err
	}
	removed := false
	for _, key := range append(append([]string{}, projectLinkKeys...), retiredLinkKeys...) {
		if _, ok := keys[key]; ok {
			delete(keys, key)
			removed = true
		}
	}
	switch {
	case !removed:
	case len(keys) > 0:
		if err := writeProjectLinkFile(path, keys); err != nil {
			return err
		}
	default:
		if err := os.Remove(path); err != nil {
			return err
		}
		_ = os.Remove(filepath.Dir(path)) // only succeeds when .missionbase is empty
	}

	if jsonOut {
		return printJSON(map[string]any{"removed": removed, "path": path})
	}
	if !exists || !removed {
		fmt.Printf("No project link in %s\n", path)
		return nil
	}
	fmt.Printf("Unlinked %s\n", path)
	return nil
}

type projectPayload struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Flow string `json:"flow"`
}

// fetchProject reads a project the agent can access (GET /api/v1/projects/:id).
func fetchProject(id string) (*projectPayload, error) {
	body, err := agentDo(http.MethodGet, "/api/v1/projects/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	var response struct {
		Project *projectPayload `json:"project"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("unexpected project response: %w", err)
	}
	project := response.Project
	if project == nil || project.ID == 0 {
		return nil, fmt.Errorf("unexpected project response: no project")
	}
	return project, nil
}

func projectDefault(args []string) error {
	switch {
	case len(args) == 0:
		cfg, err := config.LoadAgent()
		if err != nil {
			return err
		}
		if cfg.DefaultProject == "" {
			fmt.Println("No default project on this machine")
		} else {
			fmt.Println(cfg.DefaultProject)
		}
		return nil
	case len(args) == 1 && args[0] == "--clear":
		path, err := config.SetAgentDefaultProject("")
		if err != nil {
			return err
		}
		fmt.Printf("Cleared the default project in %s\n", path)
		return nil
	case len(args) == 1 && isPositiveInteger(args[0]):
		path, err := config.SetAgentDefaultProject(args[0])
		if err != nil {
			return err
		}
		fmt.Printf("Default project set to %s in %s\n", args[0], path)
		return nil
	default:
		return fmt.Errorf("%s", projectUsage)
	}
}
