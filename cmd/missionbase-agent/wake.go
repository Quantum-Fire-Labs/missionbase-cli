package main

// Scheduled wakes (#776): a turn an agent gets at a set time, once or on a
// repeat, replacing herdr-sched. Missionbase keeps them; missionbase-runner
// (or the Herdr bridge, for an agent in a terminal) claims each run and
// delivers it. See README "Wakes".

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const wakesPath = "/api/v1/agent/wakes"

const wakeUsage = `usage: missionbase-agent wake <add|ls|show|cancel> [options]

  add (--at TIME | --in DURATION | --every REPEAT) [--task ID] [--agent SLUG]
      [--name NAME] [--quiet TEXT] [--background [--cli agy|claude] [--model M]
      [--effort E] [--cwd DIR] [--permission-mode MODE] [--arg ARG ...]]
      [--json] NOTE
      Wake an agent (default: yourself) with NOTE as its turn.
        --at      9:30, 9am, tomorrow 9am, fri 14:00, 2026-12-08 09:00 or ISO 8601
        --in      30m, 2h, 1d, 1h30m
        --every   30m, 2h, 08:30, daily 08:30, weekdays 08:30, Mon,Wed 09:00,
                  Mon..Fri 08..16:00 (hourly), Sat,Sun 09..19/2:00 (every 2 hours)
      Repeats are in your Missionbase time zone (--at: this machine's).
        --task        The reply posts on the task (else in the agent's DM chat with you).
        --quiet TEXT  A reply that starts with TEXT isn't posted.
        --background  Each run is a fresh headless session; its reply is only kept as
                      the wake's last result. --cwd defaults to this folder.
  ls [--all] [--agent SLUG] [--json]   Scheduled wakes, next first (--all: finished
                                        and cancelled too).
  show ID [--json]                      One wake, with its last result.
  cancel ID [--json]                    Stop it.`

type wake struct {
	ID    int64                 `json:"id"`
	Name  string                `json:"name"`
	Note  string                `json:"note"`
	Agent struct{ Slug string } `json:"agent"`
	Task  *struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	} `json:"task"`
	Schedule     string         `json:"schedule"`
	TimeZone     string         `json:"time_zone"`
	NextAtLocal  string         `json:"next_at_local"`
	Status       string         `json:"status"`
	Mode         string         `json:"mode"`
	RunOptions   map[string]any `json:"run_options"`
	Quiet        string         `json:"quiet"`
	RunsCount    int            `json:"runs_count"`
	LastFiredAt  string         `json:"last_fired_at"`
	LastFiredOn  string         `json:"last_fired_on"`
	LastResult   string         `json:"last_result"`
	LastResultAt string         `json:"last_result_at"`
}

func wakeCommand(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Println(wakeUsage)
		return nil
	}
	switch args[0] {
	case "add":
		return wakeAdd(args[1:], time.Now())
	case "ls", "list":
		return wakeList(args[1:])
	case "show":
		return wakeOne("show", http.MethodGet, args[1:])
	case "cancel":
		return wakeOne("cancel", http.MethodDelete, args[1:])
	default:
		return fmt.Errorf("unknown wake command %q\n%s", args[0], wakeUsage)
	}
}

func wakeAdd(args []string, now time.Time) error {
	payload := map[string]any{}
	options := map[string]any{}
	var notes, runArgs []string
	at, in, every, background, jsonOut := "", "", "", false, false
	value := func(i int, flag string) (string, error) {
		if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
			return "", fmt.Errorf("%s requires a value\n%s", flag, wakeUsage)
		}
		return args[i+1], nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--at", "--in", "--every", "--task", "--agent", "--name", "--quiet", "--cli", "--model", "--effort", "--cwd", "--permission-mode", "--arg":
			v, err := value(i, arg)
			if err != nil {
				return err
			}
			i++
			switch arg {
			case "--at":
				at = v
			case "--in":
				in = v
			case "--every":
				every = v
			case "--task":
				id, err := taskIDArg(v)
				if err != nil {
					return fmt.Errorf("--task: %w", err)
				}
				payload["task_id"] = id
			case "--agent":
				payload["agent"] = strings.TrimPrefix(v, "@")
			case "--name":
				payload["name"] = v
			case "--quiet":
				payload["quiet"] = v
			case "--arg":
				runArgs = append(runArgs, v)
			default:
				options[strings.ReplaceAll(strings.TrimPrefix(arg, "--"), "-", "_")] = v
			}
		case "--background":
			background = true
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(wakeUsage)
			return nil
		default:
			if strings.HasPrefix(arg, "--") {
				return fmt.Errorf("unknown wake add option %q\n%s", arg, wakeUsage)
			}
			notes = append(notes, arg)
		}
	}

	note := strings.TrimSpace(strings.Join(notes, " "))
	if note == "" {
		return fmt.Errorf("give the note: what the agent should do when it wakes\n%s", wakeUsage)
	}
	payload["note"] = note

	given := 0
	for _, v := range []string{at, in, every} {
		if v != "" {
			given++
		}
	}
	if given != 1 {
		return fmt.Errorf("give one of --at, --in or --every\n%s", wakeUsage)
	}
	switch {
	case at != "":
		t, err := parseWakeAt(at, now)
		if err != nil {
			return err
		}
		payload["at"] = t.Format(time.RFC3339)
	case in != "":
		d, err := parseWakeIn(in)
		if err != nil {
			return err
		}
		payload["at"] = now.Add(d).Format(time.RFC3339)
	default:
		payload["every"] = every
	}

	if !background && (len(options) > 0 || len(runArgs) > 0) {
		return fmt.Errorf("--cli, --model, --effort, --cwd, --permission-mode and --arg go with --background")
	}
	if background {
		if _, ok := options["cwd"]; !ok {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			options["cwd"] = cwd
		}
		if len(runArgs) > 0 {
			options["args"] = runArgs
		}
		payload["background"] = true
		payload["run_options"] = options
	}

	body, err := agentDo(http.MethodPost, wakesPath, payload)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(strings.TrimSpace(string(body)))
		return nil
	}
	w, err := decodeWake(body)
	if err != nil {
		return err
	}
	fmt.Printf("Wake %d set for %s: %s\n", w.ID, w.Agent.Slug, wakeWhen(w))
	return nil
}

func wakeList(args []string) error {
	query, jsonOut := []string{}, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--all":
			query = append(query, "status=all")
		case "--agent":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--agent requires a slug")
			}
			query = append(query, "agent="+strings.TrimPrefix(args[i+1], "@"))
			i++
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(wakeUsage)
			return nil
		default:
			return fmt.Errorf("unknown wake ls option %q\n%s", args[i], wakeUsage)
		}
	}
	path := wakesPath
	if len(query) > 0 {
		path += "?" + strings.Join(query, "&")
	}
	body, err := agentDo(http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(strings.TrimSpace(string(body)))
		return nil
	}
	var response struct {
		Wakes []wake `json:"wakes"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("unexpected wakes response: %w", err)
	}
	if len(response.Wakes) == 0 {
		fmt.Println("No wakes scheduled")
		return nil
	}
	for _, w := range response.Wakes {
		line := fmt.Sprintf("%d  %s  %s  %s", w.ID, w.Agent.Slug, wakeWhen(w), wakeTitle(w))
		if w.LastResultAt != "" {
			line += "  (last: " + firstLine(w.LastResult, 60) + ")"
		}
		fmt.Println(line)
	}
	return nil
}

func wakeOne(command, method string, args []string) error {
	id, jsonOut := "", false
	for _, arg := range args {
		switch {
		case arg == "--json":
			jsonOut = true
		case arg == "--help" || arg == "-h":
			fmt.Println(wakeUsage)
			return nil
		case id == "" && !strings.HasPrefix(arg, "-"):
			id = arg
		default:
			return fmt.Errorf("unknown wake %s option %q\n%s", command, arg, wakeUsage)
		}
	}
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return fmt.Errorf("usage: missionbase-agent wake %s ID [--json]", command)
	}
	body, err := agentDo(method, wakesPath+"/"+id, nil)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(strings.TrimSpace(string(body)))
		return nil
	}
	w, err := decodeWake(body)
	if err != nil {
		return err
	}
	if command == "cancel" {
		fmt.Printf("Cancelled wake %d (%s)\n", w.ID, wakeTitle(w))
		return nil
	}
	fmt.Printf("Wake %d for %s: %s\n", w.ID, w.Agent.Slug, wakeWhen(w))
	if w.Name != "" {
		fmt.Printf("Name: %s\n", w.Name)
	}
	if w.Task != nil {
		fmt.Printf("Task: #%d %s\n", w.Task.ID, w.Task.Title)
	}
	if w.Mode == "background" {
		encoded, _ := json.Marshal(w.RunOptions)
		fmt.Printf("Background: %s\n", encoded)
	}
	if w.Quiet != "" {
		fmt.Printf("Quiet: replies starting %q aren't posted\n", w.Quiet)
	}
	fmt.Printf("Runs: %d", w.RunsCount)
	if w.LastFiredAt != "" {
		fmt.Printf(" (last %s on %s)", w.LastFiredAt, w.LastFiredOn)
	}
	fmt.Printf("\nNote:\n%s\n", w.Note)
	if w.LastResultAt != "" {
		fmt.Printf("Last result (%s):\n%s\n", w.LastResultAt, w.LastResult)
	}
	return nil
}

func decodeWake(body []byte) (wake, error) {
	var response struct {
		Wake wake `json:"wake"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return wake{}, fmt.Errorf("unexpected wake response: %w", err)
	}
	return response.Wake, nil
}

func wakeWhen(w wake) string {
	when := w.Status
	if w.Status == "scheduled" {
		when = "next " + w.NextAtLocal
	}
	if w.Schedule != "" {
		when = "every " + w.Schedule + ", " + when
	}
	if w.Mode == "background" {
		when += ", background"
	}
	return when
}

func wakeTitle(w wake) string {
	title := w.Name
	if title == "" {
		title = firstLine(w.Note, 60)
	}
	if w.Task != nil {
		title = fmt.Sprintf("#%d: %s", w.Task.ID, title)
	}
	return title
}

func firstLine(text string, max int) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	if r := []rune(line); len(r) > max {
		line = string(r[:max-1]) + "…"
	}
	return line
}

func taskIDArg(value string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(value), "#"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("a task id is a number like 412 or #412, got %q", value)
	}
	return id, nil
}

var wakeDurationPart = regexp.MustCompile(`^(\d+)(min|d|h|m)`)

// parseWakeIn reads 30m, 2h, 1d, 1h30m.
func parseWakeIn(value string) (time.Duration, error) {
	rest, total := strings.ToLower(strings.ReplaceAll(value, " ", "")), time.Duration(0)
	for rest != "" {
		match := wakeDurationPart.FindStringSubmatch(rest)
		if match == nil {
			return 0, fmt.Errorf("--in takes a duration like 30m, 2h, 1d or 1h30m, got %q", value)
		}
		n, _ := strconv.Atoi(match[1])
		unit := map[string]time.Duration{"d": 24 * time.Hour, "h": time.Hour, "m": time.Minute, "min": time.Minute}[match[2]]
		total += time.Duration(n) * unit
		rest = rest[len(match[0]):]
	}
	if total < time.Minute {
		return 0, fmt.Errorf("--in must be at least a minute, got %q", value)
	}
	return total, nil
}

var wakeClock = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?\s*(am|pm)?$`)

// parseWakeAt reads a time on this machine's clock: ISO 8601; [today|tomorrow|a weekday|YYYY-MM-DD] then
// 9:30, 09:30, 9am or 2:15pm. A bare time that has passed today means tomorrow; a weekday, its next one.
func parseWakeAt(value string, now time.Time) (time.Time, error) {
	value = strings.TrimSpace(value)
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, nil
	}
	fail := fmt.Errorf("--at takes a time like 9:30, 9am, tomorrow 9am, fri 14:00, 2026-12-08 09:00 or ISO 8601, got %q", value)
	words := strings.Fields(strings.ToLower(value))
	if len(words) == 0 || len(words) > 3 {
		return time.Time{}, fail
	}
	day, explicit := now, false
	if len(words) > 1 && !wakeClock.MatchString(strings.Join(words, "")) {
		switch first := words[0]; {
		case first == "today":
			explicit = true
		case first == "tomorrow":
			day, explicit = now.AddDate(0, 0, 1), true
		default:
			if d, err := time.ParseInLocation("2006-01-02", first, now.Location()); err == nil {
				day, explicit = d, true
			} else if wd, ok := weekdayNamed(first); ok {
				ahead := (int(wd) - int(now.Weekday()) + 7) % 7
				if ahead == 0 {
					ahead = 7
				}
				day, explicit = now.AddDate(0, 0, ahead), true
			} else {
				return time.Time{}, fail
			}
		}
		words = words[1:]
	}
	match := wakeClock.FindStringSubmatch(strings.Join(words, ""))
	if match == nil {
		return time.Time{}, fail
	}
	hour, _ := strconv.Atoi(match[1])
	minute := 0
	if match[2] != "" {
		minute, _ = strconv.Atoi(match[2])
	}
	switch match[3] {
	case "am", "pm":
		if hour < 1 || hour > 12 {
			return time.Time{}, fail
		}
		hour %= 12
		if match[3] == "pm" {
			hour += 12
		}
	default:
		if match[2] == "" {
			return time.Time{}, fail // a bare "9" is ambiguous
		}
	}
	if hour > 23 || minute > 59 {
		return time.Time{}, fail
	}
	t := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, now.Location())
	if !t.After(now) {
		if explicit {
			return time.Time{}, fmt.Errorf("--at %q has passed", value)
		}
		t = t.AddDate(0, 0, 1)
	}
	return t, nil
}

func weekdayNamed(word string) (time.Weekday, bool) {
	for d := time.Sunday; d <= time.Saturday; d++ {
		name := strings.ToLower(d.String())
		if len(word) >= 3 && strings.HasPrefix(name, word) {
			return d, true
		}
	}
	return 0, false
}
