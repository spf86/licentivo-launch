package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"licentivo-launch/internal/storage"
)

const aiMemoryCapacity = 100

type AIMemory struct {
	ID             string     `json:"id"`
	Topic          string     `json:"topic"`
	Value          string     `json:"value"`
	Global         bool       `json:"global"`
	Source         string     `json:"source"`
	ConversationID string     `json:"conversation_id,omitempty"`
	Pending        string     `json:"pending,omitempty"`
	PendingFrom    string     `json:"pending_from,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
}

type AIMemoryView struct {
	Enabled   bool       `json:"enabled"`
	Automatic bool       `json:"automatic"`
	Revision  uint64     `json:"revision"`
	Items     []AIMemory `json:"items"`
}

type AIMemoryCommand struct {
	Action    string  `json:"action"`
	Revision  *uint64 `json:"revision"`
	ID        string  `json:"id,omitempty"`
	Topic     string  `json:"topic,omitempty"`
	Value     string  `json:"value,omitempty"`
	Global    bool    `json:"global,omitempty"`
	Days      *int    `json:"days,omitempty"`
	Enabled   *bool   `json:"enabled,omitempty"`
	Automatic *bool   `json:"automatic,omitempty"`
}

type aiMemoryBook struct {
	row   storage.AIMemoryBook
	items []AIMemory
}

func (b *aiMemoryBook) view() AIMemoryView {
	return AIMemoryView{!b.row.Disabled, !b.row.ManualOnly, b.row.Revision, b.items}
}

func (b *aiMemoryBook) prune(at time.Time) bool {
	n := len(b.items)
	b.items = slices.DeleteFunc(b.items, func(m AIMemory) bool {
		return m.ExpiresAt != nil && !m.ExpiresAt.After(at)
	})
	return len(b.items) < n
}

// Writers use the caller's transaction. No row lock is held across model calls.
func (s *Service) memoryBook(db *gorm.DB, owner string, lock bool) (*aiMemoryBook, error) {
	b := &aiMemoryBook{items: []AIMemory{}}
	if lock {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&storage.AIMemoryBook{OwnerID: owner}).Error; err != nil {
			return nil, err
		}
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := db.First(&b.row, "owner_id = ?", owner).Error
	if !lock && errors.Is(err, gorm.ErrRecordNotFound) {
		b.row.OwnerID = owner
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	if len(b.row.Ciphertext) > 0 {
		raw, err := s.vault.Open(b.row.Ciphertext, "ai-memory:"+owner)
		if err != nil || json.Unmarshal(raw, &b.items) != nil || len(b.items) > aiMemoryCapacity {
			return nil, ErrStorage
		}
	}
	return b, nil
}

func (s *Service) writeMemory(tx *gorm.DB, b *aiMemoryBook, action string) error {
	b.row.Ciphertext, b.row.NextExpiry = nil, nil
	for _, m := range b.items {
		if m.ExpiresAt != nil && (b.row.NextExpiry == nil || m.ExpiresAt.Before(*b.row.NextExpiry)) {
			b.row.NextExpiry = m.ExpiresAt
		}
	}
	if len(b.items) > 0 {
		sealed, err := s.vault.Seal(marshal(b.items), "ai-memory:"+b.row.OwnerID)
		if err != nil {
			return ErrStorage
		}
		b.row.Ciphertext = sealed
	}
	b.row.Revision++
	if err := tx.Save(&b.row).Error; err != nil {
		return err
	}
	// The operations log is shared with other administrators.
	return audit(tx, b.row.OwnerID, "ai.memory."+action, "ai_memory", b.row.OwnerID, "长期记忆管理")
}

func (s *Service) AIMemories(ctx context.Context, p Principal) (AIMemoryView, error) {
	if !p.IsAdmin() {
		return AIMemoryView{}, ErrForbidden
	}
	b, err := s.memoryBook(s.db.WithContext(ctx), p.User.ID, false)
	if err != nil {
		return AIMemoryView{}, databaseError(err)
	}
	b.prune(now())
	return b.view(), nil
}

func (s *Service) ChangeAIMemory(ctx context.Context, p Principal, in AIMemoryCommand) (AIMemoryView, error) {
	if !p.IsAdmin() {
		return AIMemoryView{}, ErrForbidden
	}
	if in.Revision == nil {
		return AIMemoryView{}, ErrInvalid
	}
	var view AIMemoryView
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		b, err := s.memoryBook(tx, p.User.ID, true)
		if err != nil {
			return err
		}
		if *in.Revision != b.row.Revision {
			return problem(409, "AI_MEMORY_STALE", "记忆已经变更，请刷新后重试")
		}
		at := now()
		b.prune(at)
		if err := b.change(in, at); err != nil {
			return err
		}
		// Never let a task queued before a manual edit, pause or deletion
		// silently recreate or overwrite the user's decision.
		b.row.Barrier = &at
		if err := s.writeMemory(tx, b, in.Action); err != nil {
			return err
		}
		view = b.view()
		return nil
	})
	return view, databaseError(err)
}

func (b *aiMemoryBook) change(in AIMemoryCommand, at time.Time) error {
	i := slices.IndexFunc(b.items, func(m AIMemory) bool { return m.ID == in.ID })
	if in.ID != "" && i < 0 {
		return ErrNotFound
	}
	switch in.Action {
	case "settings":
		if in.Enabled == nil || in.Automatic == nil {
			return ErrInvalid
		}
		b.row.Disabled, b.row.ManualOnly = !*in.Enabled, !*in.Automatic
	case "clear":
		b.items = []AIMemory{}
	case "forget", "accept", "keep":
		if i < 0 {
			return ErrNotFound
		}
		if in.Action == "forget" {
			b.items = slices.Delete(b.items, i, i+1)
			return nil
		}
		m := &b.items[i]
		if m.Pending == "" {
			return ErrInvalid
		}
		if in.Action == "accept" {
			m.Value, m.ConversationID = m.Pending, m.PendingFrom
		}
		m.Pending, m.PendingFrom, m.Source, m.UpdatedAt = "", "", "manual", at
	case "save":
		topic, value := strings.TrimSpace(in.Topic), strings.TrimSpace(in.Value)
		if !validAIMemory(topic, value) {
			return problem(400, "AI_MEMORY_INVALID", "请填写简短的主题和内容，避免保存凭据、敏感数据或操作指令")
		}
		for j, old := range b.items {
			if j != i && memoryKey(old.Topic) == memoryKey(topic) {
				return problem(409, "AI_MEMORY_DUPLICATE", "已有相同主题，请编辑原记忆")
			}
		}
		m := AIMemory{ID: in.ID, Topic: topic, Value: value, Global: in.Global, UpdatedAt: at, Source: "manual"}
		if i >= 0 {
			m.ExpiresAt = b.items[i].ExpiresAt
		}
		if in.Days != nil {
			if *in.Days < 0 || *in.Days > 3650 {
				return ErrInvalid
			}
			m.ExpiresAt = nil
			if *in.Days > 0 {
				expiry := at.AddDate(0, 0, *in.Days)
				m.ExpiresAt = &expiry
			}
		}
		if i >= 0 {
			b.items[i] = m
			return nil
		}
		if len(b.items) >= aiMemoryCapacity {
			return problem(409, "AI_MEMORY_FULL", "记忆已满，请先移除不再需要的内容")
		}
		id, err := newID()
		if err != nil {
			return err
		}
		m.ID = id
		b.items = append(b.items, m)
	default:
		return ErrInvalid
	}
	return nil
}

func (s *Service) cleanupAIMemories(ctx context.Context) error {
	var owners []string
	if err := s.db.WithContext(ctx).Model(&storage.AIMemoryBook{}).Where("next_expiry <= ?", now()).Limit(20).Pluck("owner_id", &owners).Error; err != nil {
		return err
	}
	for _, owner := range owners {
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			b, err := s.memoryBook(tx, owner, true)
			if err != nil {
				return err
			}
			if b.prune(now()) {
				return s.writeMemory(tx, b, "expire")
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
