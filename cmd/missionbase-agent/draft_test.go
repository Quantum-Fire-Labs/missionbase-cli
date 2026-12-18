package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraftCreateJSONEmailAndSMS(t *testing.T) {
	bodyPath := filepath.Join(t.TempDir(), "body.txt")
	if err := os.WriteFile(bodyPath, []byte("Hi Sarah,\n\nAttached is the proposal."), 0o600); err != nil {
		t.Fatal(err)
	}

	server, recorded := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/drafts": fixed(201, `{"draft":{"id":42,"kind":"email","status":"draft","from_account":"daniel@quantumfire.io","to":"sarah@acme.com","cc":"ops@quantumfire.io","subject":"Q4 Proposal","body":"Hi Sarah,\n\nAttached is the proposal.","version":1}}`),
	})
	defer server.Close()
	setAgentEnv(t, server.URL)

	out, err := runCapture(t,
		"draft", "create",
		"--kind", "email",
		"--chat", "7",
		"--from", "daniel@quantumfire.io",
		"--to", "sarah@acme.com",
		"--cc", "ops@quantumfire.io",
		"--subject", "Q4 Proposal",
		"--body-file", bodyPath,
	)
	if err != nil {
		t.Fatalf("draft create failed: %v", err)
	}
	if !strings.Contains(out, "Draft #42 [draft] Email v1") || !strings.Contains(out, "Subject: Q4 Proposal") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	if len(*recorded) != 1 {
		t.Fatalf("expected 1 request, got %d", len(*recorded))
	}
	req := (*recorded)[0]
	if req.payload["kind"] != "email" || req.payload["chat_id"] != float64(7) || req.payload["from_account"] != "daniel@quantumfire.io" {
		t.Fatalf("unexpected payload: %#v", req.payload)
	}
}

func TestDraftCreateMultipartWithAttachment(t *testing.T) {
	dir := t.TempDir()
	bodyPath := filepath.Join(dir, "body.txt")
	pdfPath := filepath.Join(dir, "proposal.pdf")
	if err := os.WriteFile(bodyPath, []byte("See attached PDF."), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4\nfake pdf content"), 0o600); err != nil {
		t.Fatal(err)
	}

	var gotKind, gotTaskID, gotFilename, gotFileContent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/drafts" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		gotKind = r.FormValue("kind")
		gotTaskID = r.FormValue("task_id")
		files := r.MultipartForm.File["attachments[]"]
		if len(files) != 1 {
			t.Fatalf("expected 1 attachment, got %d", len(files))
		}
		gotFilename = files[0].Filename
		f, err := files[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		gotFileContent = string(b)

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"draft":{"id":55,"kind":"email","status":"draft","from_account":"daniel@quantumfire.io","to":"sarah@acme.com","subject":"Proposal","body":"See attached PDF.","version":1,"attachments":[{"id":1,"filename":"proposal.pdf","byte_size":25,"url":"https://dash.missionbase.app/blobs/1"}]}}`))
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)

	out, err := runCapture(t,
		"draft", "create",
		"--kind", "email",
		"--task", "#1198",
		"--from", "daniel@quantumfire.io",
		"--to", "sarah@acme.com",
		"--subject", "Proposal",
		"--body-file", bodyPath,
		"--attach", pdfPath,
	)
	if err != nil {
		t.Fatalf("draft create multipart failed: %v", err)
	}
	if gotKind != "email" || gotTaskID != "1198" || gotFilename != "proposal.pdf" || !strings.HasPrefix(gotFileContent, "%PDF-1.4") {
		t.Fatalf("unexpected multipart fields: kind=%q task=%q file=%q content=%q", gotKind, gotTaskID, gotFilename, gotFileContent)
	}
	if !strings.Contains(out, "proposal.pdf") {
		t.Fatalf("expected attachment in output:\n%s", out)
	}
}

func TestDraftUpdateShowAndMarkSent(t *testing.T) {
	bodyPath := filepath.Join(t.TempDir(), "v2.txt")
	if err := os.WriteFile(bodyPath, []byte("Updated body text."), 0o600); err != nil {
		t.Fatal(err)
	}

	server, recorded := recordServer(t, map[string]func(*http.Request) (int, string){
		"PATCH /api/v1/drafts/42":     fixed(200, `{"draft":{"id":42,"kind":"sms","status":"draft","from_account":"Quo Main","to":"+12045550148","body":"Updated body text.","version":2}}`),
		"GET /api/v1/drafts/42":       fixed(200, `{"draft":{"id":42,"kind":"sms","status":"approved","from_account":"Quo Main","to":"+12045550148","body":"Updated body text.","version":2,"edited_by_user":true}}`),
		"POST /api/v1/drafts/42/sent": fixed(200, `{"draft":{"id":42,"kind":"sms","status":"sent","from_account":"Quo Main","to":"+12045550148","body":"Updated body text.","version":2,"sent_at":"2026-12-18T19:00:00Z"}}`),
	})
	defer server.Close()
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "draft", "update", "42", "--body-file", bodyPath)
	if err != nil {
		t.Fatalf("draft update failed: %v", err)
	}
	if !strings.Contains(out, "Draft #42 [draft] SMS v2") {
		t.Fatalf("unexpected update output:\n%s", out)
	}

	out, err = runCapture(t, "draft", "show", "42")
	if err != nil {
		t.Fatalf("draft show failed: %v", err)
	}
	if !strings.Contains(out, "(edited by user)") {
		t.Fatalf("expected edited marker in show output:\n%s", out)
	}

	out, err = runCapture(t, "draft", "mark-sent", "42", "--json")
	if err != nil {
		t.Fatalf("draft mark-sent failed: %v", err)
	}
	if !strings.Contains(out, `"status":"sent"`) {
		t.Fatalf("expected JSON sent output:\n%s", out)
	}
	if len(*recorded) != 3 {
		t.Fatalf("expected 3 requests, got %d", len(*recorded))
	}
}

func TestDraftValidationErrors(t *testing.T) {
	bodyPath := filepath.Join(t.TempDir(), "b.txt")
	_ = os.WriteFile(bodyPath, []byte("hello"), 0o600)
	emptyPath := filepath.Join(t.TempDir(), "empty.txt")
	_ = os.WriteFile(emptyPath, []byte("   \n"), 0o600)

	cases := [][]string{
		{"draft", "create", "--kind", "email", "--chat", "1", "--task", "2", "--from", "a@b.com", "--to", "c@d.com", "--subject", "Hi", "--body-file", bodyPath},
		{"draft", "create", "--kind", "sms", "--chat", "1", "--from", "Quo", "--to", "2045550100", "--subject", "Nope", "--body-file", bodyPath},
		{"draft", "create", "--kind", "email", "--chat", "1", "--from", "a@b.com", "--to", "c@d.com", "--body-file", bodyPath},
		{"draft", "create", "--kind", "email", "--chat", "1", "--from", "a@b.com", "--to", "c@d.com", "--subject", "Hi", "--body", "inline"},
		{"draft", "update", "42"},
		{"draft", "update", "42", "--body-file", emptyPath},
	}
	for _, args := range cases {
		if _, err := runCapture(t, args...); err == nil {
			t.Fatalf("expected validation error for %v", args)
		}
	}
}
