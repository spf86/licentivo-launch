package app

import (
	"testing"
	"time"

	"licentivo-launch/internal/ai"
	"licentivo-launch/internal/storage"
)

func TestAutoApprovalIsBoundToRequestAndDraft(t *testing.T) {
	task := storage.AITask{Kind: "chat", CreatedAt: time.Now(), Input: marshal(aiTurn{AutoApprove: []string{"product_drafts", "document_drafts", "seo"}})}
	cases := []struct {
		action, args string
		want         bool
	}{
		{"save_product", `{"status":"draft"}`, true},
		{"save_product", `{"id":"existing","status":"draft"}`, false},
		{"save_product", `{"status":"active"}`, false},
		{"create_document", `{"publish":false}`, true},
		{"create_document", `{"publish":true}`, false},
		{"change_document", `{"command":{"action":"publish_article"}}`, false},
		{"approve_refund", `{}`, false},
		{"save_seo", `{}`, true},
	}
	for _, tc := range cases {
		p := aiProposal{Action: tc.action, Arguments: []byte(tc.args)}
		if approved := aiAutoApproves(task, p); approved != tc.want {
			t.Errorf("%s %s: %t", tc.action, tc.args, approved)
		}
	}
	for _, change := range []func(*storage.AITask){
		func(t *storage.AITask) { t.ReadOnly = true }, func(t *storage.AITask) { t.SourceConnectionID = "external" },
		func(t *storage.AITask) { t.CancelRequested = true }, func(t *storage.AITask) { t.AutoApprovalDisabled = true },
		func(t *storage.AITask) { t.CreatedAt = time.Now().Add(-25 * time.Hour) },
		func(t *storage.AITask) {
			t.Kind = "plan"
			t.Input = marshal(aiTurn{AutoApprove: []string{"seo"}, GrantStarted: time.Now().Add(-25 * time.Hour).Unix()})
		},
	} {
		restricted := task
		change(&restricted)
		if aiAutoApproves(restricted, aiProposal{Action: "save_seo"}) {
			t.Fatal("inactive grant was accepted")
		}
	}
}

func TestPlanNeedsDistinctToolEvidence(t *testing.T) {
	plan := &AIPlan{Steps: []AIPlanStep{{Title: "read", Tool: "query_system"}, {Title: "make", Tool: "propose_change", Action: "save_product"}, {Title: "check", Tool: "query_system"}}}
	var cp aiCheckpoint
	var call ai.Call
	call.Function.Name = "query_system"
	cp.recordPlanCall(plan, call)
	call.Function.Name = "propose_change"
	call.Function.Arguments = `{"action":"save_brand"}`
	cp.recordPlanCall(plan, call)
	if got := cp.missingPlanSteps(plan); len(got) != 2 || got[0] != "make" || got[1] != "check" {
		t.Fatalf("missing steps %v", got)
	}
	call.Function.Arguments = `{"action":"save_product"}`
	cp.recordPlanCall(plan, call)
	call.Function.Name = "query_system"
	cp.recordPlanCall(plan, call)
	if got := cp.missingPlanSteps(plan); len(got) != 0 {
		t.Fatal(got)
	}
}
