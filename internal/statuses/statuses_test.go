package statuses

import (
	"strings"
	"testing"
)

func TestKeysFollowTheFlow(t *testing.T) {
	want := "triage backlog todo blocked planning in_progress review ready_to_deploy deployed done not_doing"
	if got := strings.Join(Keys, " "); got != want {
		t.Fatalf("Keys = %q, want %q", got, want)
	}
	if got := strings.Join(SimpleKeys, " "); got != "backlog todo planning in_progress done not_doing" {
		t.Fatalf("SimpleKeys = %q", got)
	}
}

func TestValidFlow(t *testing.T) {
	for _, flow := range []string{"simple", "software"} {
		if !ValidFlow(flow) {
			t.Fatalf("ValidFlow(%q) = false", flow)
		}
	}
	for _, flow := range []string{"", "Software", "kanban"} {
		if ValidFlow(flow) {
			t.Fatalf("ValidFlow(%q) = true", flow)
		}
	}
}

func TestRemovedIDFlagPointsToStatusKeys(t *testing.T) {
	single := RemovedIDFlag("--task-status-id").Error()
	if !strings.Contains(single, "--task-status-id was removed") || !strings.Contains(single, "use --status KEY") || strings.Contains(single, "--status-category") {
		t.Fatalf("single = %q", single)
	}
	plural := RemovedIDFlag("--task-status-ids").Error()
	if !strings.Contains(plural, "use --status KEY[,KEY] or --status-category open|done|canceled") {
		t.Fatalf("plural = %q", plural)
	}
	if !strings.Contains(plural, "triage, backlog, todo, blocked, planning, in_progress, review, ready_to_deploy, deployed, done, not_doing") {
		t.Fatalf("plural = %q, want the fixed keys", plural)
	}
}

func TestNeedsAttentionIsRefusedToSetAndFilter(t *testing.T) {
	if err := RefuseSet("needs_attention"); err == nil || !strings.Contains(err.Error(), "task ask") {
		t.Fatalf("RefuseSet = %v", err)
	}
	for _, key := range []string{"planning", "todo", "review", "ready_to_deploy", "deployed", "done", "bogus"} {
		if err := RefuseSet(key); err != nil {
			t.Fatalf("RefuseSet(%q) = %v, want nil (the server validates other keys)", key, err)
		}
	}
	if err := RefuseFilter("todo, needs_attention", "--needs-you"); err == nil || !strings.Contains(err.Error(), "use --needs-you") {
		t.Fatalf("RefuseFilter = %v", err)
	}
	if err := RefuseFilter("planning,todo", "--needs-you"); err != nil {
		t.Fatalf("RefuseFilter(planning,todo) = %v", err)
	}
}

func TestCompleteIsRefusedToSetAndFilter(t *testing.T) {
	const want = "complete is no longer a status: use done"
	if err := RefuseSet(" complete "); err == nil || err.Error() != want {
		t.Fatalf("RefuseSet(complete) = %v, want %q", err, want)
	}
	if err := RefuseFilter("todo,complete", "--needs-you"); err == nil || err.Error() != want {
		t.Fatalf("RefuseFilter(todo,complete) = %v, want %q", err, want)
	}
	if _, _, err := StatusArgs([]string{"42", "complete"}, "usage"); err == nil || err.Error() != want {
		t.Fatalf("StatusArgs(complete) = %v, want %q", err, want)
	}
}
