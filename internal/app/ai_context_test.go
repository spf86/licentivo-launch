package app

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"licentivo-launch/internal/ai"
	"licentivo-launch/internal/storage"
)

func TestAIContextBudget(t *testing.T) {
	row := storage.AIProvider{Models: marshal([]ai.Model{{ID: "small", ContextWindow: 8192}, {ID: "large", ContextWindow: 1000000}})}
	if aiContextWindow(row, "small") != 8192 || aiContextWindow(row, "large") != 128<<10 || aiContextWindow(row, "other") != 32<<10 {
		t.Fatal("wrong selected model window")
	}
	c := aiChatContext{system: ai.Message{Role: "system", Content: "plan"}, current: ai.Message{Role: "user", Content: "current"}, cp: &aiCheckpoint{}}
	n := c.tokens()
	c.tools = []ai.Tool{{Name: "lookup", Description: strings.Repeat("tool", 200)}}
	c.current.Content += strings.Repeat("附件", 500)
	c.current.Images = []ai.Image{{MIME: "image/png", Data: []byte("private")}}
	c.cp.Notes = strings.Repeat("进度", 250)
	if c.tokens() < n+3300 {
		t.Fatal("tools, attachments and notes must count against the input budget")
	}
	for _, unit := range []string{"a", "数", "💡", "混合 JSON {}"} {
		text := "goal" + strings.Repeat(unit, 10000) + "last"
		excerpt := aiExcerpt(text, 128)
		if !utf8.ValidString(excerpt) || aiTextTokens(excerpt) > 128 || !strings.HasPrefix(excerpt, "goal") || !strings.HasSuffix(excerpt, "last") {
			t.Fatal("invalid excerpt", excerpt)
		}
	}
}

func TestAIContextKeepsToolPairsAndSteering(t *testing.T) {
	receipt := aiReceiptPrefix + "completed result-123"
	cp := aiCheckpoint{
		Steered: 1, PlanEvidence: []bool{true}, Waiting: []string{"pending"}, Rounds: 5, Notes: "old summary",
		Messages: []ai.Message{
			{Role: "user", Content: "最新要求"},
			{Role: "assistant", Reasoning: "hidden-reasoning", ToolCalls: []ai.Call{{ID: "a"}, {ID: "b"}}},
			{Role: "tool", ToolCallID: "a", Content: strings.Repeat("old data", 20000)},
			{Role: "tool", ToolCallID: "b", Content: "old receipt"},
			{Role: "user", Content: receipt},
			{Role: "assistant", ToolCalls: []ai.Call{{ID: "c"}, {ID: "d"}}},
			{Role: "tool", ToolCallID: "c", Content: "recent 1"},
			{Role: "tool", ToolCallID: "d", Content: "recent 2"},
		},
	}
	var restored aiCheckpoint
	if json.Unmarshal(cp.checkpointData(), &restored) != nil || len(restored.Messages) != len(cp.Messages) {
		t.Fatal("checkpoint lost the original exchange before semantic compaction")
	}
	c := aiChatContext{window: 32768, cp: &restored}
	transcript, recent := c.splitWork(800)
	if strings.Contains(transcript, "hidden-reasoning") || !strings.Contains(transcript, "old receipt") || strings.Contains(transcript, "最新要求") {
		t.Fatal("invalid summarization source")
	}
	if len(recent) != 5 || recent[0].Content != "最新要求" || recent[1].Content != receipt || len(recent[2].ToolCalls) != 2 || recent[3].ToolCallID != "c" || recent[4].ToolCallID != "d" {
		t.Fatal("lost pinned data or split tool result group")
	}
	_, tiny := c.splitWork(22)
	if len(tiny) != 2 || tiny[0].Content != "最新要求" || tiny[1].Content != receipt {
		t.Fatal("orphan tool result or lost steering on a forced cut")
	}
	if restored.Notes != "old summary" || !restored.PlanEvidence[0] || restored.Waiting[0] != "pending" || restored.Rounds != 5 || restored.Steered != 1 {
		t.Fatal("context altered actual execution state")
	}
}

func TestAIWorkTranscriptSharesSpaceBetweenTools(t *testing.T) {
	long := strings.Repeat("业务数据", 30000)
	got := aiWorkTranscript([]ai.Message{
		{Role: "assistant", Reasoning: "private", ToolCalls: []ai.Call{{ID: "one"}, {ID: "two"}, {ID: "three"}}},
		{Role: "tool", ToolCallID: "one", Content: "start-a" + long + "end-a"},
		{Role: "tool", ToolCallID: "two", Content: "confirmed-order-312"},
		{Role: "tool", ToolCallID: "three", Content: "start-b" + long + "end-b"},
	}, 1000)
	if aiTextTokens(got) > 1000 || strings.Contains(got, "private") {
		t.Fatal("invalid tool transcript budget or private reasoning")
	}
	for _, part := range []string{"one", "two", "three", "start-a", "end-a", "confirmed-order-312", "start-b", "end-b"} {
		if !strings.Contains(got, part) {
			t.Errorf("lost %q in large tool batch", part)
		}
	}
}
