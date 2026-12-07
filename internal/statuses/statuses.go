// Package statuses holds Missionbase's fixed task status keys and the flows
// that use them (#709). There is one list of eleven keys; each project picks a
// flow, which decides the statuses its tasks may take. There are no
// per-project status ids.
//
// The order is the flow: backlog (not for now: not planned yet, or work that
// shouldn't go ahead at the moment), todo (the queue of work to plan: task
// next hands these out and task start moves them to planning), planning
// (being planned with its owner, not built: the agent asks questions and
// writes the plan into the task) and in_progress (being built, once the owner
// approves the plan). Software projects add triage before backlog (where
// their new tasks land, waiting for a decision: todo, backlog or not_doing)
// and blocked after todo (waiting on other tasks or something outside
// Missionbase: `task block`; it goes back to where it was once every task it
// waits on is done, deployed or not_doing) (#778), then review (finished and
// verified, waiting for the owner to look at what `task review` listed),
// ready_to_deploy (the owner moved it here, or told the agent to: merge it
// into master and deploy it) and deployed (live). done closes the task;
// not_doing drops it.
//
// Flows, set per project with `projects update <id> --flow simple|software`:
//   - simple (the default, and for tasks with no project): backlog, todo,
//     planning, in_progress, done, not_doing
//   - software: all eleven keys
//
// Agents may set any status in the project's flow; the server checks the key
// against the flow and refuses one the project doesn't use. `task review`
// moves a task to review with its completion message and check items and
// keeps the agent's run open. Check items never change a task's status: they
// only show the owner what to look at, and the owner's notes come back as
// task messages while the task stays in review. Only the owner moving the
// task to ready_to_deploy (or telling the agent to) starts a deploy; the
// agent then merges and deploys it and sets deployed.
//
// A todo or planning task has a planning mode: questions (the default) or
// session (planned one-on-one with the owner in the task's chat; see
// PlanningSession). The owner sets session in todo; task start keeps it.
//
// "Needs you" is not a status: a task needs its owner while it has open
// questions or a live permission prompt (needs_you in task payloads).
// needs_attention was a status until 2026-11, and complete was the closing
// status until 2026-12 (now done); both are refused here.
package statuses

import (
	"errors"
	"fmt"
	"strings"
)

// Keys are the task status keys, in display order. A project's flow uses all
// of them (software) or a subset (simple: see SimpleKeys).
var Keys = []string{"triage", "backlog", "todo", "blocked", "planning", "in_progress", "review", "ready_to_deploy", "deployed", "done", "not_doing"}

// SimpleKeys are the statuses of the simple flow, the default.
var SimpleKeys = []string{"backlog", "todo", "planning", "in_progress", "done", "not_doing"}

// Flows are the project flows `projects update --flow` accepts.
var Flows = []string{"simple", "software"}

// ValidFlow reports whether flow is a project flow key.
func ValidFlow(flow string) bool {
	for _, key := range Flows {
		if flow == key {
			return true
		}
	}
	return false
}

// Removed status keys.
const (
	NeedsAttention = "needs_attention"
	Complete       = "complete"
)

// RefuseSet rejects setting a removed status: needs_attention (pointing to
// task ask) and complete (now done). Other keys are passed through for the
// server to validate against the project's flow.
func RefuseSet(status string) error {
	switch strings.TrimSpace(status) {
	case NeedsAttention:
		return fmt.Errorf("needs_attention is no longer a status: ask the task's owner with `missionbase-agent task ask <task-id> \"question\"`; the task needs you (needs_you) while questions are open, and its status stays as it is")
	case Complete:
		return ErrComplete
	}
	return nil
}

// ErrComplete is the refusal for the removed complete status.
var ErrComplete = errors.New("complete is no longer a status: use done")

// RefuseFilter rejects filtering by a removed status in a comma-separated list,
// pointing to the given needs-you flag (needs_attention) or done (complete).
func RefuseFilter(statusList, needsYouFlag string) error {
	for _, key := range strings.Split(statusList, ",") {
		switch strings.TrimSpace(key) {
		case NeedsAttention:
			return fmt.Errorf("needs_attention is no longer a status: use %s to list tasks waiting on their owner (open questions or a permission prompt)", needsYouFlag)
		case Complete:
			return ErrComplete
		}
	}
	return nil
}

// RemovedIDFlag explains that a task status id flag (--task-status-id or
// --task-status-ids) no longer exists and what to use instead.
func RemovedIDFlag(flag string) error {
	replacement := "--status KEY"
	if strings.HasSuffix(flag, "ids") {
		replacement = "--status KEY[,KEY] or --status-category open|done|canceled"
	}
	return fmt.Errorf("%s was removed: task statuses are fixed keys (%s); use %s", flag, strings.Join(Keys, ", "), replacement)
}

// Planning modes: how a task is planned with its owner (#346).
// "questions" (the default) asks the owner Missionbase Questions; "session"
// plans it one-on-one with an agent in the task's chat, without Questions.
const (
	PlanningQuestions = "questions"
	PlanningSession   = "session"
)

// StatusArgs parses `task status <task-id> <status> [--session | --questions]`
// and returns the task id and the PATCH payload: {"status": KEY}, plus
// "planning_mode" when --session or --questions is given (the server refuses
// session outside planning). usage is the command's usage line.
func StatusArgs(args []string, usage string) (string, map[string]string, error) {
	var positional []string
	mode := ""
	for _, arg := range args {
		switch arg {
		case "--session", "--questions":
			next := strings.TrimPrefix(arg, "--")
			if mode != "" && mode != next {
				return "", nil, fmt.Errorf("use --session or --questions, not both\n%s", usage)
			}
			mode = next
		default:
			if strings.HasPrefix(arg, "--") {
				return "", nil, fmt.Errorf("unknown task status option %q\n%s", arg, usage)
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) != 2 {
		return "", nil, fmt.Errorf("%s", usage)
	}
	taskID, status := positional[0], strings.TrimSpace(positional[1])
	if status == "" {
		return "", nil, fmt.Errorf("status is required")
	}
	if err := RefuseSet(status); err != nil {
		return "", nil, err
	}
	payload := map[string]string{"status": status}
	if mode != "" {
		payload["planning_mode"] = mode
	}
	return taskID, payload, nil
}
