package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"licentivo-launch/internal/ai"
	"licentivo-launch/internal/storage"
)

var errAIYield = errors.New("AI task checkpoint saved")

// Only completed tool rounds cross a worker lease. The checkpoint is private
// to the worker and encrypted with the instance vault.
type aiCheckpoint struct {
	Rounds        int
	Steered       int
	Messages      []ai.Message
	Waiting       []string
	Notes         string
	PlanSubmitted bool
	PlanPrompted  bool
	PlanEvidence  []bool
	PlanBlocked   bool
}

// Associate one successful tool invocation with at most one approved step.
func (cp *aiCheckpoint) recordPlanCall(plan *AIPlan, call ai.Call) {
	if plan == nil {
		return
	}
	if len(cp.PlanEvidence) != len(plan.Steps) {
		cp.PlanEvidence = make([]bool, len(plan.Steps))
	}
	var change aiProposal
	if call.Function.Name == "propose_change" && ai.Decode([]byte(call.Function.Arguments), &change) != nil {
		return
	}
	for i, step := range plan.Steps {
		if !cp.PlanEvidence[i] && step.Tool == call.Function.Name && step.Action == change.Action {
			cp.PlanEvidence[i] = true
			return
		}
	}
}

func (cp *aiCheckpoint) missingPlanSteps(plan *AIPlan) []string {
	var missing []string
	if plan != nil && !cp.PlanBlocked {
		for i, step := range plan.Steps {
			if i >= len(cp.PlanEvidence) || !cp.PlanEvidence[i] {
				missing = append(missing, step.Title)
			}
		}
	}
	return missing
}

func (s *Service) saveAIRound(ctx context.Context, t storage.AITask, cp aiCheckpoint) error {
	sealed, err := s.vault.Seal(cp.checkpointData(), "ai-checkpoint:"+t.ID)
	if err != nil {
		return ErrStorage
	}
	r := s.db.WithContext(ctx).Model(&storage.AITask{}).Where("id = ? AND status = 'running' AND run_id = ? AND cancel_requested = false", t.ID, t.RunID).Updates(map[string]any{
		"checkpoint": sealed, "tool_in_flight": false, "result": marshal(map[string]any{"rounds": cp.Rounds}),
	})
	if r.Error != nil {
		return ErrStorage
	}
	if r.RowsAffected != 1 {
		return errAIStopped
	}
	return nil
}

func (s *Service) readAICheckpoint(t storage.AITask) (aiCheckpoint, error) {
	var cp aiCheckpoint
	if len(t.Checkpoint) == 0 {
		return cp, nil
	}
	raw, err := s.vault.Open(t.Checkpoint, "ai-checkpoint:"+t.ID)
	if err != nil || json.Unmarshal(raw, &cp) != nil {
		return cp, ErrStorage
	}
	return cp, nil
}

// Keep completed rounds intact across worker leases so the next model step
// can summarize them. This is only a last-resort guard for MEDIUMBLOB storage.
func (cp aiCheckpoint) checkpointData() []byte {
	raw := marshal(cp)
	for len(cp.Messages) > 1 && len(raw) > 12<<20 {
		end := 1
		for end < len(cp.Messages) && cp.Messages[end].Role == "tool" {
			end++
		}
		if end == len(cp.Messages) {
			break
		}
		cp.Notes = aiExcerpt(cp.Notes+"\n"+aiWorkTranscript(cp.Messages[:end], 2048), 2048)
		cp.Messages = cp.Messages[end:]
		raw = marshal(cp)
	}
	return raw
}

func (s *Service) yieldAI(ctx context.Context, t storage.AITask, cp aiCheckpoint, status, phase string, delay time.Duration) error {
	sealed, err := s.vault.Seal(cp.checkpointData(), "ai-checkpoint:"+t.ID)
	if err != nil {
		return ErrStorage
	}
	update := s.db.WithContext(ctx).Model(&storage.AITask{}).Where("id = ? AND run_id = ? AND status = 'running' AND cancel_requested = false", t.ID, t.RunID).Updates(map[string]any{
		"checkpoint": sealed, "status": status, "tool_in_flight": false, "run_id": "", "lease_until": nil, "available_at": now().Add(delay), "updated_at": now(),
		"result": marshal(map[string]any{"phase": phase, "rounds": cp.Rounds, "waiting_for": cp.Waiting}),
	})
	if update.Error != nil {
		return ErrStorage
	}
	if update.RowsAffected != 1 {
		return errAIStopped
	}
	return errAIYield
}

func (s *Service) aiChildReceipts(ctx context.Context, t storage.AITask, ids []string) (receipt string, pending, blocked bool, err error) {
	var rows []storage.AITask
	err = s.db.WithContext(ctx).Select("id,status,title,result,error,created_at").Where("id IN ? AND conversation_id = ? AND owner_id = ? AND parent_task_id = ?", ids, t.ConversationID, t.OwnerID, t.ID).Order("created_at,id").Find(&rows).Error
	if err != nil || len(rows) != len(ids) {
		return "", false, false, ErrStorage
	}
	var report strings.Builder
	for _, r := range rows {
		if r.Status == "awaiting_confirmation" && time.Since(r.CreatedAt) > 24*time.Hour {
			update := s.db.WithContext(ctx).Model(&storage.AITask{}).Where("id = ? AND status = 'awaiting_confirmation'", r.ID).Update("status", "expired")
			if update.Error != nil {
				return "", false, false, ErrStorage
			}
			if update.RowsAffected == 0 {
				return "", true, false, nil
			}
			r.Status = "expired"
		}
		if slices.Contains([]string{"queued", "running", "awaiting_confirmation", "submitted"}, r.Status) {
			return "", true, false, nil
		}
		blocked = blocked || r.Status != "completed"
		result := []rune(string(r.Result))
		fmt.Fprintf(&report, "%s %s %s %s %s\n", r.ID, r.Title, r.Status, r.Error, string(result[:min(len(result), 4000)]))
	}
	return report.String(), false, blocked, nil
}

func validAIApprovalScopes(scopes []string) bool {
	seen := map[string]bool{}
	for _, s := range scopes {
		if seen[s] || !slices.Contains([]string{"document_drafts", "documents_publish", "product_drafts", "catalog_setup", "plan_setup", "seo"}, s) {
			return false
		}
		seen[s] = true
	}
	return true
}

func aiAutoApproves(t storage.AITask, in aiProposal) bool {
	if t.AutoApprovalDisabled || t.ReadOnly || t.SourceConnectionID != "" || (t.Kind != "chat" && t.Kind != "plan") || t.CancelRequested || time.Since(t.CreatedAt) > 24*time.Hour {
		return false
	}
	var turn aiTurn
	if ai.Decode(t.Input, &turn) != nil || !validAIApprovalScopes(turn.AutoApprove) {
		return false
	}
	if turn.GrantStarted > 0 && time.Since(time.Unix(turn.GrantStarted, 0)) > 24*time.Hour {
		return false
	}
	hasScope := func(scope string) bool { return slices.Contains(turn.AutoApprove, scope) }
	switch in.Action {
	case "save_seo", "save_geo", "batch_save_seo_geo":
		return hasScope("seo")
	case "save_brand", "set_default_product", "save_download", "save_policy":
		return hasScope("catalog_setup")
	case "save_product":
		if hasScope("catalog_setup") {
			var args aiProductChange
			return ai.Decode(in.Arguments, &args) == nil && args.Status != "archived"
		}
		var args aiProductChange
		return hasScope("product_drafts") && ai.Decode(in.Arguments, &args) == nil && args.ID == "" && (args.Status == "draft" || args.Status == "")
	case "create_document":
		if hasScope("documents_publish") {
			return true
		}
		var args aiCreateDocumentInput
		return hasScope("document_drafts") && ai.Decode(in.Arguments, &args) == nil && !args.Publish
	case "batch_create_documents":
		if hasScope("documents_publish") {
			return true
		}
		var args aiBatchDocumentsInput
		if !hasScope("document_drafts") || ai.Decode(in.Arguments, &args) != nil {
			return false
		}
		for _, item := range args.Articles {
			if item.Publish {
				return false
			}
		}
		return true
	case "change_document":
		var args aiDocumentChange
		if ai.Decode(in.Arguments, &args) != nil {
			return false
		}
		if hasScope("documents_publish") {
			return !slices.Contains([]string{"delete_group", "delete_article"}, args.Command.Action)
		}
		return hasScope("document_drafts") && slices.Contains([]string{"create_group", "rename_group", "create_article", "save_article"}, args.Command.Action)
	case "save_plan":
		var args aiPlanChange
		return hasScope("plan_setup") && ai.Decode(in.Arguments, &args) == nil &&
			(args.PublishEnvironment == "" || args.PublishEnvironment == "sandbox")
	case "save_mapping", "refresh_licentivo_catalog":
		return hasScope("plan_setup")
	case "publish_plan":
		var args aiTarget
		return hasScope("plan_setup") && ai.Decode(in.Arguments, &args) == nil && args.Environment == "sandbox"
	}
	return false
}
