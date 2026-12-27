package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestMCPListTasksNamedDateBounds(t *testing.T) {
	a, db, _ := newFullTestApp(t, "")
	_, callTool := newMCPTestSession(t, a)
	_, open, _, _, _, checklist, _ := seedWorkflowAndProject(t, db, "Calendar")
	for _, tc := range []struct {
		zone, day, before, first, last, after string
	}{
		// Local midnight through the last second on 23- and 25-hour days.
		{"America/Chicago", "2026-03-08", "2026-03-08T05:59:59Z", "2026-03-08T06:00:00Z", "2026-03-09T04:59:59Z", "2026-03-09T05:00:00Z"},
		{"America/New_York", "2026-11-01", "2026-11-01T03:59:59Z", "2026-11-01T04:00:00Z", "2026-11-02T04:59:59Z", "2026-11-02T05:00:00Z"},
	} {
		for _, start := range []string{tc.before, tc.first, tc.last, tc.after} {
			id := seedTaskInDB(t, db, checklist, open, start)
			testdb.MustExec(t, db, "UPDATE task SET timePlannedStart = ? WHERE id = ?", start, id)
		}
		res := callTool("list_tasks", map[string]any{
			"timezone": tc.zone, "planned_from": tc.day, "planned_to": tc.day,
		})
		text := res.Content[0].(*mcp.TextContent).Text
		if res.IsError {
			t.Fatalf("list_tasks in %s: %s", tc.zone, text)
		}
		var out struct {
			Tasks []struct{ Name string }
		}
		testdb.NoErr(t, json.Unmarshal([]byte(text), &out))
		if len(out.Tasks) != 2 || out.Tasks[0].Name != tc.first || out.Tasks[1].Name != tc.last {
			t.Errorf("tasks for %s in %s = %v, want only %s and %s", tc.day, tc.zone, out.Tasks, tc.first, tc.last)
		}
	}
	if res := callTool("list_tasks", map[string]any{"timezone": "America/Nowhere"}); !res.IsError {
		t.Fatal("invalid timezone accepted")
	}
}

func TestMCPTaskAttachments(t *testing.T) {
	a, db, _ := newFullTestApp(t, "")
	_, callTool := newMCPTestSession(t, a)
	_, open, _, _, _, checklist, _ := seedWorkflowAndProject(t, db, "Screenshots")
	taskID := seedTaskInDB(t, db, checklist, open, "Bug report")
	otherID := seedTaskInDB(t, db, checklist, open, "Different task")
	png := makeValidPNG(t)
	upload := func(task int) int {
		t.Helper()
		image, err := a.attachmentService.Create(task, png)
		testdb.NoErr(t, err)
		return image.ID
	}
	shot, unused, foreign := upload(taskID), upload(taskID), upload(otherID)
	remote := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("MCP fetched a remote image")
	}))
	defer remote.Close()

	// Only the first image belongs to this task and has a local reference.
	body := fmt.Sprintf(`[
		{"type":"img","url":"/api/attachment/%[1]d","alt":"Crash","children":[{"text":""}]},
		{"type":"img","url":"/api/attachment/%[1]d"},
		{"type":"img","url":"/api/attachment/%[2]d"},
		{"type":"img","url":"%[3]s/api/attachment/%[4]d"}
	]`, shot, foreign, remote.URL, unused)
	_, err := a.taskService.UpdateTaskBody(taskID, body)
	testdb.NoErr(t, err)

	getTask := func() string {
		t.Helper()
		res := callTool("get_task", map[string]any{"task_id": taskID})
		if res.IsError || len(res.Content) != 1 {
			t.Fatalf("unexpected get_task result: %+v", res)
		}
		raw, err := json.Marshal(res)
		testdb.NoErr(t, err)
		if bytes.Contains(raw, []byte(base64.StdEncoding.EncodeToString(png))) {
			t.Fatal("get_task included image bytes")
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	var details struct {
		BodyMarkdown string `json:"body_markdown"`
		BodyLossy    bool   `json:"body_lossy"`
		Attachments  []struct {
			ID   int    `json:"id"`
			Mime string `json:"mime"`
			Size int    `json:"size_bytes"`
		} `json:"attachments"`
	}
	testdb.NoErr(t, json.Unmarshal([]byte(getTask()), &details))
	if !details.BodyLossy || !strings.Contains(details.BodyMarkdown, fmt.Sprintf("![Crash](/api/attachment/%d)", shot)) {
		t.Fatalf("description or lossy flag changed: %+v", details)
	}
	if len(details.Attachments) != 1 || details.Attachments[0].ID != shot || details.Attachments[0].Mime != "image/png" || details.Attachments[0].Size != len(png) {
		t.Fatalf("expected metadata for only the attached screenshot, got %+v", details.Attachments)
	}
	read := func(task, id int) *mcp.CallToolResult {
		t.Helper()
		return callTool("get_task_attachment", map[string]any{"task_id": task, "attachment_id": id})
	}
	res := read(taskID, shot)
	if res.IsError || len(res.Content) != 1 || res.StructuredContent != nil {
		t.Fatalf("expected a single image: %+v", res)
	}
	image, ok := res.Content[0].(*mcp.ImageContent)
	if !ok || image.MIMEType != "image/png" || !bytes.Equal(image.Data, png) {
		t.Fatal("MCP did not return the original PNG as image content")
	}

	denied := func(task, id int) {
		t.Helper()
		res := read(task, id)
		if !res.IsError || len(res.Content) != 1 || res.StructuredContent != nil {
			t.Fatalf("task %d attachment %d should be unavailable", task, id)
		}
		if msg := res.Content[0].(*mcp.TextContent).Text; msg != "requested resource not found" {
			t.Fatalf("unexpected error for task %d attachment %d: %s", task, id, msg)
		}
	}
	denied(taskID, unused)
	denied(taskID, foreign)
	denied(otherID, foreign)
	denied(taskID, 999999)
	if !read(0, shot).IsError || !read(taskID, -1).IsError {
		t.Fatal("non-positive task or attachment ID accepted")
	}

	// Removing the image from the description must revoke an earlier read
	// even though the underlying upload remains in SQLite.
	_, err = a.taskService.UpdateTaskBody(taskID, "[]")
	testdb.NoErr(t, err)
	denied(taskID, shot)
	if text := getTask(); !strings.Contains(text, `"attachments":[]`) {
		t.Fatalf("expected an empty attachment list: %s", text)
	}
	_, err = a.taskService.UpdateTaskBody(taskID, body)
	testdb.NoErr(t, err)
	_, err = a.taskService.DeleteTask(taskID)
	testdb.NoErr(t, err)
	denied(taskID, shot)
}

func TestMCPRejectsInvalidStoredImages(t *testing.T) {
	a, db, _ := newFullTestApp(t, "")
	_, callTool := newMCPTestSession(t, a)
	_, open, _, _, _, checklist, _ := seedWorkflowAndProject(t, db, "Images")
	taskID := seedTaskInDB(t, db, checklist, open, "Screenshots")
	png := makeValidPNG(t)
	shot, err := a.attachmentService.Create(taskID, png)
	testdb.NoErr(t, err)
	_, err = a.taskService.UpdateTaskBody(taskID, fmt.Sprintf(`[{"type":"img","url":"/api/attachment/%d"}]`, shot.ID))
	testdb.NoErr(t, err)
	oversize := make([]byte, services.MaxAttachmentBytes+1)
	copy(oversize, png)
	for _, tc := range []struct {
		mime string
		data []byte
		size int
	}{
		{"image/svg+xml", []byte("<svg/>"), 6},
		{"image/png", []byte("<svg/>"), 6},
		{"image/jpeg", png, len(png)},
		{"image/png", png, len(png) - 1},
		{"image/png", oversize, len(oversize)},
	} {
		testdb.MustExec(t, db, "UPDATE attachment SET mime = ?, data = ?, size = ? WHERE id = ?", tc.mime, tc.data, tc.size, shot.ID)
		res := callTool("get_task_attachment", map[string]any{"task_id": taskID, "attachment_id": shot.ID})
		if !res.IsError {
			t.Fatalf("accepted invalid %s image of declared size %d", tc.mime, tc.size)
		}
	}
}
