package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"licentivo-launch/internal/ai"
	"licentivo-launch/internal/storage"
)

// Messages are immutable. The (time, id) pair selects the first unsummarized
// message even when several messages arrived in the same microsecond.
type aiHistorySummary struct {
	Through time.Time
	LastID  string
	Text    string
}

type aiHistoryItem struct {
	at      time.Time
	id      string
	message ai.Message
}

type aiHistory struct {
	summary   aiHistorySummary
	sealed    []byte
	transient bool
	recent    []aiHistoryItem
	tokens    int
	through   aiHistoryItem
}

func (h *aiHistory) foldFirst() {
	h.through = h.recent[0]
	h.tokens -= aiMessageTokens(h.through.message)
	h.recent = h.recent[1:]
}

func aiHistoryKey(task storage.AITask) string {
	return "ai-history:" + task.OwnerID + ":" + task.ConversationID
}

func (h *aiHistory) unread(db *gorm.DB, task storage.AITask) *gorm.DB {
	q := db.Model(&storage.AIMessage{}).Select("id,created_at,role,content").
		Where("conversation_id = ? AND created_at <= ? AND task_id <> ? AND role IN ?",
			task.ConversationID, task.CreatedAt, task.ID, []string{"user", "assistant"})
	if h.summary.LastID != "" {
		q = q.Where("(created_at > ? OR (created_at = ? AND id > ?))", h.summary.Through, h.summary.Through, h.summary.LastID)
	}
	return q
}

func (s *Service) loadAIHistory(ctx context.Context, task storage.AITask, c *aiChatContext) error {
	db := s.db.WithContext(ctx)
	var conversation storage.AIConversation
	if db.Select("context_summary").First(&conversation, "id = ? AND owner_id = ? AND archived = ?", task.ConversationID, task.OwnerID, false).Error != nil {
		return ErrStorage
	}
	h := &c.history
	h.sealed = conversation.ContextSummary
	if len(h.sealed) > 0 {
		raw, err := s.vault.Open(h.sealed, aiHistoryKey(task))
		if err != nil || json.Unmarshal(raw, &h.summary) != nil || h.summary.LastID == "" || h.summary.Through.IsZero() || h.summary.Text == "" {
			return ErrStorage
		}
		// A later conversation turn may have run while this task was paused.
		// Never read future instructions or replace the newer summary.
		if !h.summary.Through.Before(task.CreatedAt) {
			h.summary = aiHistorySummary{}
			h.transient = true
		}
	}
	// Read one extra row to detect an older prefix without loading the whole
	// conversation. That prefix is summarized from oldest to newest below.
	rows, err := h.unread(db, task).Order("created_at DESC,id DESC").Limit(65).Rows()
	if err != nil {
		return ErrStorage
	}
	defer rows.Close()
	for rows.Next() {
		var item aiHistoryItem
		if rows.Scan(&item.id, &item.at, &item.message.Role, &item.message.Content) != nil {
			return ErrStorage
		}
		cost := aiMessageTokens(item.message)
		if len(h.recent) == 64 || h.tokens+cost > c.window {
			h.through = item
			break
		}
		h.tokens += cost
		h.recent = append(h.recent, item)
	}
	if rows.Err() != nil {
		return ErrStorage
	}
	slices.Reverse(h.recent)
	return nil
}

// A legacy conversation can exceed even the summarizer's own window. Only
// advance to the last row actually included in this batch. Keep the newest
// messages available even if the provider cannot summarize the older ones.
func (h *aiHistory) batch(db *gorm.DB, task storage.AITask, limit int) (string, error) {
	rows, err := h.unread(db, task).
		Where("(created_at < ? OR (created_at = ? AND id <= ?))", h.through.at, h.through.at, h.through.id).
		Order("created_at,id").Limit(256).Rows()
	if err != nil {
		return "", ErrStorage
	}
	defer rows.Close()
	var records strings.Builder
	for rows.Next() {
		var item aiHistoryItem
		if rows.Scan(&item.id, &item.at, &item.message.Role, &item.message.Content) != nil {
			return "", ErrStorage
		}
		line := string(marshal(item.message)) + "\n"
		cost := aiTextTokens(line)
		if cost > limit && records.Len() > 0 {
			break
		}
		records.WriteString(aiExcerpt(line, limit))
		h.summary.Through, h.summary.LastID = item.at, item.id
		limit -= cost
		if limit <= 0 {
			break
		}
	}
	if rows.Err() != nil || records.Len() == 0 {
		return "", ErrStorage
	}
	return records.String(), nil
}

func (s *Service) saveAIHistory(ctx context.Context, task storage.AITask, h *aiHistory) error {
	sealed, err := s.vault.Seal(marshal(h.summary), aiHistoryKey(task))
	if err != nil {
		return ErrStorage
	}
	// MySQL's null-safe equality also handles the first write. A competing
	// worker that advanced the cursor wins, without changing conversation order.
	r := s.db.WithContext(ctx).Model(&storage.AIConversation{}).
		Where("id = ? AND owner_id = ? AND archived = ? AND context_summary <=> ?", task.ConversationID, task.OwnerID, false, h.sealed).
		UpdateColumn("context_summary", sealed)
	if r.Error != nil {
		return ErrStorage
	}
	if r.RowsAffected == 0 {
		h.transient = true
	}
	h.sealed = sealed
	return nil
}

func (s *Service) compactAIHistory(ctx context.Context, task storage.AITask, c *aiChatContext) (bool, error) {
	h := &c.history
	for batch := 0; h.through.id != ""; batch++ {
		if batch >= 2 {
			if h.transient {
				h.through = aiHistoryItem{}
				return false, nil
			}
			// Release the worker. The next lease uses the saved cursor and
			// continues without replaying the current task's tool calls.
			return false, s.yieldAI(ctx, task, *c.cp, "queued", "compacting", 0)
		}
		part, err := h.batch(s.db.WithContext(ctx), task, c.sourceLimit())
		if err != nil {
			return false, err
		}
		text, ok := c.summarize(ctx, s.aiClient(), h.summary.Text, part)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if _, _, err := s.aiTaskControl(ctx, task.ID, task.RunID); err != nil {
			return false, err
		}
		h.summary.Text = text
		if !ok {
			h.transient = true
			h.through = aiHistoryItem{}
			return false, nil
		}
		if !h.transient {
			if err := s.saveAIHistory(ctx, task, h); err != nil {
				return false, err
			}
		}
		if h.summary.LastID == h.through.id {
			h.through = aiHistoryItem{}
		}
	}
	return true, nil
}
