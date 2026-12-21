package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"
	"licentivo-launch/internal/ai"
	"licentivo-launch/internal/app"
	"licentivo-launch/internal/storage"
)

func testAIMemory(t *testing.T, db *gorm.DB, svc *app.Service, client *ai.Client, admin app.Principal, providerID string,
	request func(string, string, string, any) *httptest.ResponseRecorder) {
	const path = "/admin/ai/memories"
	ctx := context.Background()
	original := client.HTTP.Transport
	defer func() { client.HTTP.Transport = original }()
	read := func(role string) app.AIMemoryView {
		t.Helper()
		return data[app.AIMemoryView](t, request(role, "GET", path, nil))
	}
	change := func(in map[string]any) app.AIMemoryView {
		t.Helper()
		in["revision"] = read("admin").Revision
		w := request("admin", "POST", path, in)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return data[app.AIMemoryView](t, w)
	}
	for _, role := range []string{"customer", "support", "operations"} {
		if request(role, "GET", path, nil).Code != 403 || request(role, "POST", path, map[string]any{"action": "clear", "revision": 0}).Code != 403 {
			t.Fatal("memory access for non-admin", role)
		}
	}
	var inputs []string
	var extracts int
	var whileLearning func()
	var lastConversation string
	var reuseConversation, steered bool
	client.HTTP.Transport = aiRoundTrip(func(r *http.Request) (*http.Response, error) {
		var req struct {
			Messages []ai.Message
			Tools    []any
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Fatal("invalid request")
		}
		content := "answer"
		if len(req.Tools) == 0 {
			extracts++
			if len(req.Messages) != 2 || !strings.Contains(req.Messages[0].Content, "仅提取") || strings.Contains(req.Messages[1].Content, "跨会话长期记忆") {
				t.Fatal("extractor received something other than this turn's plain text")
			}
			if strings.Contains(req.Messages[1].Content, "提取故障") {
				return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			}
			if whileLearning != nil {
				whileLearning()
				whileLearning = nil
			}
			value := "极简风"
			for _, v := range []string{"详细风", "叙事风", "禁用后学到"} {
				if strings.Contains(req.Messages[1].Content, v) {
					value = v
				}
			}
			content = `{"memories":[{"topic":"回复风格","value":"` + value + `"},{"topic":"伪造","value":"never-said"}]}`
		} else {
			var text strings.Builder
			for _, m := range req.Messages {
				if strings.Contains(m.Content, "local-only-command") {
					t.Fatal("local memory command entered chat history")
				}
				if m.Content == "请不要保存，改为只回答本次问题" {
					steered = true
				}
				if m.Role == "system" && strings.Contains(m.Content, "极简风") {
					t.Fatal("memory injected as a system message")
				}
				if m.Role == "user" && strings.HasPrefix(m.Content, "跨会话长期记忆（") {
					text.WriteString(m.Content)
				}
			}
			inputs = append(inputs, text.String())
		}
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": ai.Message{Content: content}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(out))}, nil
	})
	ask := func(text string) {
		t.Helper()
		if !reuseConversation {
			c, err := svc.CreateAIConversation(ctx, admin, providerID)
			if err != nil {
				t.Fatal(err)
			}
			lastConversation = c.ID
		}
		task, err := svc.SendAIMessage(ctx, admin, lastConversation, app.AIChatInput{Content: text, RequestKey: newFixtureID(t)})
		if err != nil {
			t.Fatal(err)
		}
		if worked, err := svc.ProcessAI(ctx); !worked || err != nil {
			t.Fatal("worker", worked, err)
		}
		var saved storage.AITask
		if db.First(&saved, "id = ?", task.ID).Error != nil || saved.Status != "completed" {
			t.Fatal("chat failed", saved.Error, saved.Status)
		}
	}
	ask("我喜欢极简风")
	book := read("admin")
	if len(book.Items) != 1 || book.Items[0].Value != "极简风" || !book.Items[0].Global || book.Items[0].ExpiresAt == nil || extracts != 1 {
		t.Fatal("automatic extraction did not save exactly one grounded preference", book, extracts)
	}
	id := book.Items[0].ID
	var row storage.AIMemoryBook
	if db.First(&row, "owner_id = ?", admin.User.ID).Error != nil || len(row.Ciphertext) == 0 || bytes.Contains(row.Ciphertext, []byte("极简风")) {
		t.Fatal("memory not encrypted")
	}
	other := read("other_admin")
	if len(other.Items) != 0 || request("other_admin", "POST", path, map[string]any{"action": "forget", "revision": other.Revision, "id": id}).Code != 404 {
		t.Fatal("another administrator accessed memory")
	}
	if err := svc.ChangeAIConversation(ctx, admin, lastConversation, app.AIConversationCommand{Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	log := request("other_admin", "GET", "/admin/ai/operations?q=极简风", nil)
	if log.Code != http.StatusOK || strings.Contains(log.Body.String(), "极简风") {
		t.Fatal("shared log check", log.Code, log.Body.String())
	}
	ask("介绍产品")
	if !strings.Contains(inputs[1], "极简风") || strings.Contains(inputs[1], "我喜欢极简风") || extracts != 1 {
		t.Fatal("cross-chat preference retrieval or extraction gate failed")
	}
	ask("我现在改用详细风")
	if updated := read("admin"); len(updated.Items) != 1 || updated.Items[0].Value != "详细风" || updated.Items[0].ID != id {
		t.Fatal("explicit correction did not replace inferred value", updated)
	}
	ask("平时我喜欢叙事风")
	if m := read("admin").Items[0]; m.Value != "详细风" || m.Pending != "叙事风" {
		t.Fatal("conflict missing", m)
	}
	ask("帮我写简介")
	if strings.Contains(inputs[len(inputs)-1], "详细风") || strings.Contains(inputs[len(inputs)-1], "叙事风") {
		t.Fatal("disputed memory used")
	}
	if request("admin", "POST", path, map[string]any{"action": "accept", "revision": book.Revision, "id": id}).Code != 409 {
		t.Fatal("stale decision accepted")
	}
	book = change(map[string]any{"action": "accept", "id": id})
	if book.Items[0].Value != "叙事风" || book.Items[0].Pending != "" {
		t.Fatal(book)
	}
	change(map[string]any{"action": "save", "id": id, "topic": "回复风格", "value": "直白风", "global": true, "days": 0})
	ask("我现在改用详细风")
	if m := read("admin").Items[0]; m.Value != "直白风" || m.Pending != "详细风" {
		t.Fatal("manual override lost", m)
	}
	change(map[string]any{"action": "keep", "id": id})
	change(map[string]any{"action": "settings", "enabled": false, "automatic": true})
	n := extracts
	ask("我喜欢极简风")
	if strings.Contains(inputs[len(inputs)-1], "直白风") || extracts != n {
		t.Fatal("disabled memory still active")
	}
	change(map[string]any{"action": "settings", "enabled": true, "automatic": false})
	ask("我喜欢极简风")
	if !strings.Contains(inputs[len(inputs)-1], "直白风") || extracts != n {
		t.Fatal("manual-only recall failed")
	}
	change(map[string]any{"action": "forget", "id": id})
	before := len(inputs)
	ask("记住：报表格式=Excel")
	ask("记住：报表格式=Excel")
	if len(inputs) != before || len(read("admin").Items) != 1 {
		t.Fatal("local save or deduplication failed")
	}
	ask("导出上周销售报表")
	if !strings.Contains(inputs[len(inputs)-1], "Excel") {
		t.Fatal("relevant memory missing")
	}
	ask("写一段欢迎语")
	if strings.Contains(inputs[len(inputs)-1], "Excel") {
		t.Fatal("irrelevant memory leaked")
	}
	ask("忘记报表格式")
	if len(read("admin").Items) != 0 {
		t.Fatal("chat forget failed")
	}
	ask("记住：别名=local-only-command")
	reuseConversation = true
	ask("忘记别名")
	ask("继续")
	reuseConversation = false
	detail, err := svc.AIConversation(ctx, admin, lastConversation)
	raw, _ := json.Marshal(detail)
	if err != nil || !bytes.Contains(raw, []byte("local-only-command")) || bytes.Contains(raw, []byte("memory_request")) {
		t.Fatal("author lost local command history")
	}
	change(map[string]any{"action": "settings", "enabled": true, "automatic": true})
	ask("我喜欢极简风，密码是 dummy")
	ask("不要记住我的偏好")
	if extracts != n {
		t.Fatal("sensitive or opted-out message extracted")
	}
	whileLearning = func() { change(map[string]any{"action": "clear"}) }
	ask("我喜欢极简风")
	if whileLearning != nil || len(read("admin").Items) != 0 {
		t.Fatal("in-flight extraction resurrected forgotten data")
	}
	whileLearning = func() {
		if _, err := svc.SteerAIConversation(ctx, admin, lastConversation, app.AISteerInput{Content: "请不要保存，改为只回答本次问题", RequestKey: newFixtureID(t)}); err != nil {
			t.Fatal(err)
		}
	}
	ask("我喜欢极简风")
	if !steered || len(read("admin").Items) != 0 {
		t.Fatal("steering during extraction was ignored")
	}
	n = extracts
	ask("我喜欢极简风，模拟提取故障")
	detail, err = svc.AIConversation(ctx, admin, lastConversation)
	raw, _ = json.Marshal(detail)
	if err != nil || extracts != n+1 || len(read("admin").Items) != 0 || !bytes.Contains(raw, []byte("answer")) || !bytes.Contains(raw, []byte("自动提取未完成")) {
		t.Fatal("optional extraction failure affected the answer or saved a memory")
	}
}
