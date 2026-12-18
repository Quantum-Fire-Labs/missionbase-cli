package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/config"
	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/httpclient"
)

const draftUsage = `usage:
  missionbase-agent draft create --kind email|sms (--chat ID | --task ID) --from ACCOUNT --to RECIPIENT [--cc CC] [--bcc BCC] [--subject SUBJECT] --body-file PATH [--attach PATH ...] [--json]
  missionbase-agent draft update <id> [--from ACCOUNT] [--to RECIPIENT] [--cc CC] [--bcc BCC] [--subject SUBJECT] [--body-file PATH] [--attach PATH ...] [--clear-attachments] [--json]
  missionbase-agent draft show <id> [--json]
  missionbase-agent draft mark-sent <id> [--json]`

type draftPayload struct {
	Draft draftRecord `json:"draft"`
}

type draftRecord struct {
	ID             int64             `json:"id"`
	Kind           string            `json:"kind"`
	Status         string            `json:"status"`
	DraftableType  string            `json:"draftable_type"`
	DraftableID    int64             `json:"draftable_id"`
	ChatID         *int64            `json:"chat_id"`
	TaskID         *int64            `json:"task_id"`
	FromAccount    string            `json:"from_account"`
	To             string            `json:"to"`
	Cc             string            `json:"cc"`
	Bcc            string            `json:"bcc"`
	Subject        string            `json:"subject"`
	Body           string            `json:"body"`
	Version        int               `json:"version"`
	EditedByUser   bool              `json:"edited_by_user"`
	ApprovedAt     string            `json:"approved_at"`
	SentAt         string            `json:"sent_at"`
	DismissedAt    string            `json:"dismissed_at"`
	Attachments    []draftAttachment `json:"attachments"`
}

type draftAttachment struct {
	ID          int64  `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	ByteSize    int64  `json:"byte_size"`
	Image       bool   `json:"image"`
	URL         string `json:"url"`
}

func draftCommand(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Println(draftUsage)
		return nil
	}
	switch args[0] {
	case "create":
		return draftCreate(args[1:])
	case "update":
		return draftUpdate(args[1:])
	case "show":
		return draftShow(args[1:])
	case "mark-sent":
		return draftMarkSent(args[1:])
	default:
		return fmt.Errorf("unknown draft subcommand %q\n%s", args[0], draftUsage)
	}
}

func draftCreate(args []string) error {
	var (
		kind, fromAccount, to, cc, bcc, subject, bodyFile string
		chatID, taskID                                    int64
		attaches                                          []string
		asJSON                                            bool
	)

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			fmt.Println(draftUsage)
			return nil
		case "--kind":
			if i+1 >= len(args) {
				return fmt.Errorf("--kind requires email or sms")
			}
			i++
			kind = strings.ToLower(strings.TrimSpace(args[i]))
		case "--chat":
			if i+1 >= len(args) {
				return fmt.Errorf("--chat requires a chat id")
			}
			i++
			id, err := positiveIDArg(args[i], "chat")
			if err != nil {
				return err
			}
			chatID = id
		case "--task":
			if i+1 >= len(args) {
				return fmt.Errorf("--task requires a task id")
			}
			i++
			id, err := taskIDArg(args[i])
			if err != nil {
				return err
			}
			taskID = id
		case "--from":
			if i+1 >= len(args) {
				return fmt.Errorf("--from requires an account or line")
			}
			i++
			fromAccount = strings.TrimSpace(args[i])
		case "--to":
			if i+1 >= len(args) {
				return fmt.Errorf("--to requires a recipient")
			}
			i++
			to = strings.TrimSpace(args[i])
		case "--cc":
			if i+1 >= len(args) {
				return fmt.Errorf("--cc requires a value")
			}
			i++
			cc = strings.TrimSpace(args[i])
		case "--bcc":
			if i+1 >= len(args) {
				return fmt.Errorf("--bcc requires a value")
			}
			i++
			bcc = strings.TrimSpace(args[i])
		case "--subject":
			if i+1 >= len(args) {
				return fmt.Errorf("--subject requires a value")
			}
			i++
			subject = strings.TrimSpace(args[i])
		case "--body-file":
			if i+1 >= len(args) {
				return fmt.Errorf("--body-file requires a path")
			}
			i++
			bodyFile = args[i]
		case "--body", "--message", "--text", "--body-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--attach":
			if i+1 >= len(args) {
				return fmt.Errorf("--attach requires a file path")
			}
			i++
			attaches = append(attaches, args[i])
		case "--json":
			asJSON = true
		default:
			return fmt.Errorf("unknown option %q", args[i])
		}
	}

	if kind != "email" && kind != "sms" {
		return fmt.Errorf("--kind must be email or sms")
	}
	if (chatID == 0 && taskID == 0) || (chatID > 0 && taskID > 0) {
		return fmt.Errorf("provide exactly one of --chat ID or --task ID")
	}
	if fromAccount == "" {
		return fmt.Errorf("--from is required")
	}
	if to == "" {
		return fmt.Errorf("--to is required")
	}
	if kind == "email" && subject == "" {
		return fmt.Errorf("--subject is required for email drafts")
	}
	if kind == "sms" && (subject != "" || cc != "" || bcc != "") {
		return fmt.Errorf("--subject, --cc, and --bcc are only valid for email drafts")
	}
	if bodyFile == "" {
		return fmt.Errorf("--body-file PATH is required")
	}
	bodyText, err := readBodyFile(bodyFile)
	if err != nil {
		return err
	}
	bodyText = normalizeAgentAuthoredBody(bodyText)
	if strings.TrimSpace(bodyText) == "" {
		return fmt.Errorf("draft body cannot be empty")
	}

	var resp []byte
	if len(attaches) > 0 {
		fields := map[string]string{
			"kind":         kind,
			"from_account": fromAccount,
			"to":           to,
			"body":         bodyText,
		}
		if chatID > 0 {
			fields["chat_id"] = strconv.FormatInt(chatID, 10)
		} else {
			fields["task_id"] = strconv.FormatInt(taskID, 10)
		}
		if cc != "" {
			fields["cc"] = cc
		}
		if bcc != "" {
			fields["bcc"] = bcc
		}
		if subject != "" {
			fields["subject"] = subject
		}
		resp, err = agentDoMultipart(http.MethodPost, "/api/v1/drafts", fields, attaches)
	} else {
		payload := map[string]any{
			"kind":         kind,
			"from_account": fromAccount,
			"to":           to,
			"body":         bodyText,
		}
		if chatID > 0 {
			payload["chat_id"] = chatID
		} else {
			payload["task_id"] = taskID
		}
		if cc != "" {
			payload["cc"] = cc
		}
		if bcc != "" {
			payload["bcc"] = bcc
		}
		if subject != "" {
			payload["subject"] = subject
		}
		resp, err = agentDo(http.MethodPost, "/api/v1/drafts", payload)
	}
	if err != nil {
		return err
	}
	return printDraftResponse(resp, asJSON)
}

func draftUpdate(args []string) error {
	var (
		idStr                                    string
		fromAccount, to, cc, bcc, subject        string
		hasFrom, hasTo, hasCc, hasBcc, hasSubj   bool
		bodyFile                                 string
		attaches                                 []string
		clearAttachments, asJSON                 bool
	)

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			fmt.Println(draftUsage)
			return nil
		case "--from":
			if i+1 >= len(args) {
				return fmt.Errorf("--from requires a value")
			}
			i++
			fromAccount = strings.TrimSpace(args[i])
			hasFrom = true
		case "--to":
			if i+1 >= len(args) {
				return fmt.Errorf("--to requires a value")
			}
			i++
			to = strings.TrimSpace(args[i])
			hasTo = true
		case "--cc":
			if i+1 >= len(args) {
				return fmt.Errorf("--cc requires a value")
			}
			i++
			cc = strings.TrimSpace(args[i])
			hasCc = true
		case "--bcc":
			if i+1 >= len(args) {
				return fmt.Errorf("--bcc requires a value")
			}
			i++
			bcc = strings.TrimSpace(args[i])
			hasBcc = true
		case "--subject":
			if i+1 >= len(args) {
				return fmt.Errorf("--subject requires a value")
			}
			i++
			subject = strings.TrimSpace(args[i])
			hasSubj = true
		case "--body-file":
			if i+1 >= len(args) {
				return fmt.Errorf("--body-file requires a path")
			}
			i++
			bodyFile = args[i]
		case "--body", "--message", "--text", "--body-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--attach":
			if i+1 >= len(args) {
				return fmt.Errorf("--attach requires a file path")
			}
			i++
			attaches = append(attaches, args[i])
		case "--clear-attachments":
			clearAttachments = true
		case "--json":
			asJSON = true
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown option %q", args[i])
			}
			if idStr != "" {
				return fmt.Errorf("unexpected argument %q", args[i])
			}
			idStr = args[i]
		}
	}

	draftID, err := positiveIDArg(idStr, "draft")
	if err != nil {
		return err
	}

	var bodyText string
	hasBody := false
	if bodyFile != "" {
		raw, err := readBodyFile(bodyFile)
		if err != nil {
			return err
		}
		bodyText = normalizeAgentAuthoredBody(raw)
		if strings.TrimSpace(bodyText) == "" {
			return fmt.Errorf("draft body cannot be empty")
		}
		hasBody = true
	}

	if !hasFrom && !hasTo && !hasCc && !hasBcc && !hasSubj && !hasBody && len(attaches) == 0 && !clearAttachments {
		return fmt.Errorf("provide at least one field or attachment change to update draft #%d", draftID)
	}

	path := fmt.Sprintf("/api/v1/drafts/%d", draftID)
	var resp []byte
	if len(attaches) > 0 {
		fields := map[string]string{}
		if hasFrom {
			fields["from_account"] = fromAccount
		}
		if hasTo {
			fields["to"] = to
		}
		if hasCc {
			fields["cc"] = cc
		}
		if hasBcc {
			fields["bcc"] = bcc
		}
		if hasSubj {
			fields["subject"] = subject
		}
		if hasBody {
			fields["body"] = bodyText
		}
		if clearAttachments {
			fields["clear_attachments"] = "true"
		}
		resp, err = agentDoMultipart(http.MethodPatch, path, fields, attaches)
	} else {
		payload := map[string]any{}
		if hasFrom {
			payload["from_account"] = fromAccount
		}
		if hasTo {
			payload["to"] = to
		}
		if hasCc {
			payload["cc"] = cc
		}
		if hasBcc {
			payload["bcc"] = bcc
		}
		if hasSubj {
			payload["subject"] = subject
		}
		if hasBody {
			payload["body"] = bodyText
		}
		if clearAttachments {
			payload["clear_attachments"] = true
		}
		resp, err = agentDo(http.MethodPatch, path, payload)
	}
	if err != nil {
		return err
	}
	return printDraftResponse(resp, asJSON)
}

func draftShow(args []string) error {
	var idStr string
	var asJSON bool
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			fmt.Println(draftUsage)
			return nil
		case "--json":
			asJSON = true
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown option %q", args[i])
			}
			if idStr != "" {
				return fmt.Errorf("unexpected argument %q", args[i])
			}
			idStr = args[i]
		}
	}
	draftID, err := positiveIDArg(idStr, "draft")
	if err != nil {
		return err
	}
	resp, err := agentDo(http.MethodGet, fmt.Sprintf("/api/v1/drafts/%d", draftID), nil)
	if err != nil {
		return err
	}
	return printDraftResponse(resp, asJSON)
}

func draftMarkSent(args []string) error {
	var idStr string
	var asJSON bool
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			fmt.Println(draftUsage)
			return nil
		case "--json":
			asJSON = true
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown option %q", args[i])
			}
			if idStr != "" {
				return fmt.Errorf("unexpected argument %q", args[i])
			}
			idStr = args[i]
		}
	}
	draftID, err := positiveIDArg(idStr, "draft")
	if err != nil {
		return err
	}
	resp, err := agentDo(http.MethodPost, fmt.Sprintf("/api/v1/drafts/%d/sent", draftID), map[string]any{})
	if err != nil {
		return err
	}
	return printDraftResponse(resp, asJSON)
}

func positiveIDArg(raw, label string) (int64, error) {
	v := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if v == "" {
		return 0, fmt.Errorf("%s id is required", label)
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s id must be a positive number, got %q", label, raw)
	}
	return id, nil
}

func agentDoMultipart(method, path string, fields map[string]string, attaches []string) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	if cfg.AgentSlug == "" {
		return nil, fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return nil, err
		}
	}
	for _, attachPath := range attaches {
		if err := addMultipartFile(writer, "attachments[]", attachPath); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	client := httpclient.New(cfg)
	var resp []byte
	switch method {
	case http.MethodPost:
		resp, err = client.PostWithContentType(path, buf.Bytes(), writer.FormDataContentType())
	case http.MethodPatch:
		resp, err = client.PatchWithContentType(path, buf.Bytes(), writer.FormDataContentType())
	default:
		return nil, fmt.Errorf("unsupported multipart method %s", method)
	}
	if err != nil {
		return nil, readableAPIError(err)
	}
	return resp, nil
}

func printDraftResponse(raw []byte, asJSON bool) error {
	if asJSON {
		fmt.Println(strings.TrimSpace(string(raw)))
		return nil
	}
	var env draftPayload
	if err := json.Unmarshal(raw, &env); err != nil || env.Draft.ID == 0 {
		fmt.Println(strings.TrimSpace(string(raw)))
		return nil
	}
	d := env.Draft
	kindLabel := "Email"
	if d.Kind == "sms" {
		kindLabel = "SMS"
	}
	edited := ""
	if d.EditedByUser {
		edited = " (edited by user)"
	}
	fmt.Printf("Draft #%d [%s] %s v%d%s\n", d.ID, d.Status, kindLabel, d.Version, edited)
	fmt.Printf("From: %s\n", d.FromAccount)
	fmt.Printf("To: %s\n", d.To)
	if d.Cc != "" {
		fmt.Printf("Cc: %s\n", d.Cc)
	}
	if d.Bcc != "" {
		fmt.Printf("Bcc: %s\n", d.Bcc)
	}
	if d.Subject != "" {
		fmt.Printf("Subject: %s\n", d.Subject)
	}
	if len(d.Attachments) > 0 {
		fmt.Println("Attachments:")
		for _, a := range d.Attachments {
			fmt.Printf("  - %s (%d bytes): %s\n", a.Filename, a.ByteSize, a.URL)
		}
	}
	fmt.Println()
	fmt.Println(d.Body)
	return nil
}
