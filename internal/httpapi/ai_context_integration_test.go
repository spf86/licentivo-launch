package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"licentivo-launch/internal/ai"
	"licentivo-launch/internal/app"
	"licentivo-launch/internal/storage"
)

func testAIContext(t *testing.T, db *gorm.DB, svc *app.Service, client *ai.Client, admin app.Principal, providerID string) {
	ctx := context.Background()
	original := client.HTTP.Transport
	defer func() { client.HTTP.Transport = original }()
	var prompts, summaries []string
	var mode, conversationID string
	client.HTTP.Transport = aiRoundTrip(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []ai.Message
			Tools    []ai.Tool
			Model    string
		}
		if json.Unmarshal(raw, &req) != nil || req.Model != "test-chat" {
			t.Fatal("unexpected model request")
		}
		response := func(status int, body string) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		reply := ai.Message{Content: "done"}
		query := ai.Call{ID: "lookup", Type: "function"}
		query.Function.Name = "query_system"
		query.Function.Arguments = `{"area":"recovery"}`
		if len(req.Tools) == 0 {
			if len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" ||
				bytes.Contains(raw, []byte("hidden-thought")) || bytes.Contains(raw, []byte("current-only")) {
				t.Fatal("summary received privileged or current input")
			}
			summaries = append(summaries, req.Messages[1].Content)
			reply.Content = fmt.Sprintf("memory-%d", len(summaries))
			switch mode {
			case "fallback":
				reply.ToolCalls = []ai.Call{query} // never execute a summarizer's tool call
			case "steer", "stop":
				task, err := svc.SteerAIConversation(ctx, admin, conversationID, app.AISteerInput{Content: "new-instruction", RequestKey: newFixtureID(t)})
				if err != nil || !bytes.Contains(task.Result, []byte("compacting")) {
					t.Fatal("unable to steer during compaction", err)
				}
				if mode == "stop" {
					if _, err := svc.DecideAITask(ctx, admin, task.ID, "stop"); err != nil {
						t.Fatal(err)
					}
				}
			}
		} else {
			prompts = append(prompts, string(raw))
			if (mode == "overflow" && len(prompts) == 1) || mode == "reject" {
				return response(400, `{"error":{"code":"context_length_exceeded","message":"do-not-echo"}}`)
			}
			if mode == "checkpoint" {
				switch len(prompts) {
				case 1:
					reply = ai.Message{Content: "tool-start" + strings.Repeat("数据", 17000), Reasoning: "hidden-thought", ToolCalls: []ai.Call{query}}
				case 2:
					return response(503, "{}")
				}
			}
		}
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": reply}}})
		return response(200, string(out))
	})
	fixture := func(name string, count int) string {
		t.Helper()
		mode, summaries, prompts = name, nil, nil
		c, err := svc.CreateAIConversation(ctx, admin, providerID)
		if err != nil {
			t.Fatal(err)
		}
		// Exercise both halves of the cursor with equal timestamps.
		at := time.Now().UTC().Add(-time.Minute)
		size := 45
		if name == "backlog" {
			size = 650
		}
		for i := range count {
			id := fmt.Sprintf("%s-%012d", c.ID[:23], i)
			m := storage.AIMessage{ID: id, ConversationID: c.ID, TaskID: id, CreatedAt: at, Role: []string{"user", "assistant"}[i%2],
				Content: fmt.Sprintf("item-%03d ", i) + strings.Repeat("记录", size)}
			if err := db.Create(&m).Error; err != nil {
				t.Fatal(err)
			}
		}
		conversationID = c.ID
		return c.ID
	}
	process := func(id, want string) storage.AITask {
		t.Helper()
		if worked, err := svc.ProcessAI(ctx); !worked || err != nil {
			t.Fatal("worker", worked, err)
		}
		var task storage.AITask
		if db.First(&task, "id = ?", id).Error != nil || task.Status != want {
			t.Fatal("task state", task.Status, task.Error, string(task.Result))
		}
		return task
	}
	send := func(id, status string) storage.AITask {
		t.Helper()
		task, err := svc.SendAIMessage(ctx, admin, id, app.AIChatInput{Content: "current-only", RequestKey: newFixtureID(t)})
		if err != nil {
			t.Fatal(err)
		}
		return process(task.ID, status)
	}
	stored := func(id string) []byte {
		t.Helper()
		var c storage.AIConversation
		if db.First(&c, "id = ?", id).Error != nil {
			t.Fatal("conversation disappeared")
		}
		return c.ContextSummary
	}
	id := fixture("history", 70)
	send(id, "completed")
	send(id, "completed")
	if len(summaries) != 1 || !strings.Contains(summaries[0], "item-000") || strings.Contains(summaries[0], "item-069") || len(prompts) != 2 {
		t.Fatal("wrong history split or paid again for the same summary")
	}
	for _, prompt := range prompts {
		if !strings.Contains(prompt, "memory-1") || strings.Contains(prompt, "item-000") || !strings.Contains(prompt, "item-069") || !strings.Contains(prompt, "current-only") {
			t.Fatal("summary or recent messages not reused")
		}
	}
	if sealed := stored(id); len(sealed) == 0 || bytes.Contains(sealed, []byte("memory-1")) {
		t.Fatal("missing or plaintext conversation summary")
	}
	detail, err := svc.AIConversation(ctx, admin, id)
	view, _ := json.Marshal(detail)
	if err != nil || bytes.Contains(view, []byte("memory-1")) || !bytes.Contains(view, []byte("item-000")) || !bytes.Contains(view, []byte(`"role":"context"`)) {
		t.Fatal("history lost, summary leaked or compaction not visible")
	}
	// A second compaction must merge the earlier summary, not replay its rows.
	mode, prompts = "overflow", nil
	send(id, "completed")
	if len(prompts) != 2 || len(summaries) != 2 || !strings.Contains(summaries[1], "memory-1") || strings.Contains(summaries[1], "item-000") ||
		!strings.Contains(prompts[1], "memory-2") || len(prompts[1]) >= len(prompts[0]) {
		t.Fatal("overflow did not produce one smaller retry")
	}
	id = fixture("reject", 10)
	task := send(id, "paused")
	if len(prompts) != 2 || len(summaries) != 1 || bytes.Contains(task.Result, []byte("do-not-echo")) {
		t.Fatal("repeated rejection was retried or echoed")
	}
	id = fixture("fallback", 70)
	send(id, "completed")
	if len(prompts) != 1 || len(summaries) != 1 || len(stored(id)) != 0 || !strings.Contains(prompts[0], "原文节选") || !strings.Contains(prompts[0], "item-069") {
		t.Fatal("summary failure lost recent history or poisoned the cursor")
	}
	id = fixture("checkpoint", 0)
	task = send(id, "paused")
	if len(task.Checkpoint) == 0 || bytes.Contains(task.Checkpoint, []byte("memory-1")) || len(summaries) != 1 || !strings.Contains(summaries[0], "tool-start") || !strings.Contains(summaries[0], "lookup") {
		t.Fatal("tool compaction missed the checkpoint")
	}
	if _, err := svc.DecideAITask(ctx, admin, task.ID, "continue"); err != nil {
		t.Fatal(err)
	}
	process(task.ID, "completed")
	var receipts int64
	if db.Model(&storage.AIMessage{}).Where("conversation_id = ? AND role = 'tool'", id).Count(&receipts).Error != nil ||
		receipts != 1 || len(prompts) != 3 || len(summaries) != 1 || !strings.Contains(prompts[2], "memory-1") || len(stored(id)) != 0 {
		t.Fatal("resume replayed tools, lost task memory or leaked it into conversation history")
	}
	id = fixture("backlog", 60)
	task = send(id, "queued")
	if len(prompts) != 0 || len(summaries) != 2 || !bytes.Contains(task.Result, []byte("compacting")) {
		t.Fatal("expected a checkpoint between history batches")
	}
	process(task.ID, "completed")
	if len(prompts) != 1 || len(summaries) < 3 || !strings.Contains(prompts[0], "item-059") {
		t.Fatal("did not resume history compaction")
	}
	seen := strings.Join(summaries, "\n") + prompts[0]
	for i := range 60 {
		if strings.Count(seen, fmt.Sprintf("item-%03d ", i)) != 1 {
			t.Fatalf("message %d omitted or duplicated across summary batches", i)
		}
	}
	id = fixture("steer", 65)
	send(id, "completed")
	if len(prompts) != 1 || strings.Count(prompts[0], "new-instruction") != 1 {
		t.Fatal("instruction received during summary not applied to the next model call")
	}
	id = fixture("stop", 65)
	send(id, "cancelled")
	if len(prompts) != 0 || len(stored(id)) != 0 {
		t.Fatal("cancelled summary persisted or started a chat request")
	}
}
