package storage

import (
	"encoding/json"
	"testing"
)

func TestSnapshotBeforeDocumentLibrary(t *testing.T) {
	products := json.RawMessage(`[{"ID":"product","Content":{"guide":"original product text"}}]`)
	snap := Snapshot{Format: "licentivo-launch-backup-v1", MasterKey: make([]byte, 32), Tables: []SnapshotTable{{Name: "products", Rows: products}}}
	names := []string{"products", "document_libraries"}
	entries, err := snapshotEntries(snap, names)
	if err != nil || string(entries["document_libraries"]) != "[]" || string(entries["products"]) != string(products) {
		t.Fatal("legacy product backup was not preserved", err)
	}

	snap.TableCount = 2
	if _, err := snapshotEntries(snap, names); err == nil {
		t.Fatal("accepted an incomplete backup with a declared table count")
	}
	documents := json.RawMessage(`[{"ProductID":"product","Version":1}]`)
	snap.Tables = append(snap.Tables, SnapshotTable{Name: "document_libraries", Rows: documents})
	entries, err = snapshotEntries(snap, names)
	if err != nil || string(entries["document_libraries"]) != string(documents) {
		t.Fatal("current document library was not preserved", err)
	}
}

func TestLegacySnapshotWithoutAITables(t *testing.T) {
	base := Snapshot{Format: "licentivo-launch-backup-v1", MasterKey: make([]byte, 32), Tables: []SnapshotTable{{Name: "users", Rows: json.RawMessage("[]")}}}
	names := []string{"users", "ai_providers", "ai_conversations", "ai_messages", "ai_tasks", "ai_artifacts", "ai_schedules"}
	entries, err := snapshotEntries(base, names)
	if err != nil || string(entries["ai_tasks"]) != "[]" {
		t.Fatal("pre-AI snapshot rejected", err)
	}
	base.Tables = append(base.Tables, SnapshotTable{Name: "ai_providers", Rows: json.RawMessage(`[{"ID":"existing"}]`)})
	if _, err := snapshotEntries(base, names); err == nil {
		t.Fatal("partial AI backup silently lost history")
	}
}

func TestSnapshotBeforeAIMemory(t *testing.T) {
	snap := Snapshot{Format: "licentivo-launch-backup-v1", MasterKey: make([]byte, 32), Tables: []SnapshotTable{{Name: "ai_conversations", Rows: json.RawMessage(`[{"ID":"existing"}]`)}}}
	entries, err := snapshotEntries(snap, []string{"ai_conversations", "ai_memory_books"})
	if err != nil || string(entries["ai_memory_books"]) != "[]" || string(entries["ai_conversations"]) != `[{"ID":"existing"}]` {
		t.Fatal("pre-memory archive rejected", err)
	}
}

func TestSnapshotBeforeReversalTableRemainsRestorable(t *testing.T) {
	base := Snapshot{Format: "licentivo-launch-backup-v1", MasterKey: make([]byte, 32), Tables: []SnapshotTable{{Name: "payments", Rows: json.RawMessage("[]")}, {Name: "orders", Rows: json.RawMessage("[]")}}}
	names := []string{"orders", "payments", "payment_reversals"}
	entries, err := snapshotEntries(base, names)
	if err != nil || string(entries["payment_reversals"]) != "[]" {
		t.Fatal("pre-reversal v1 archive rejected", err)
	}
	for _, tables := range [][]SnapshotTable{base.Tables[:1], append(append([]SnapshotTable{}, base.Tables...), base.Tables[0]), append(append([]SnapshotTable{}, base.Tables...), SnapshotTable{Name: "unknown", Rows: json.RawMessage("[]")})} {
		bad := base
		bad.Tables = tables
		if _, err := snapshotEntries(bad, names); err == nil {
			t.Fatal("incomplete, duplicate or unknown archive accepted")
		}
	}
}

func TestExternalTablesOptionalOnlyForLegacyArchives(t *testing.T) {
	base := Snapshot{Format: "licentivo-launch-backup-v1", MasterKey: make([]byte, 32), Tables: []SnapshotTable{{Name: "orders", Rows: json.RawMessage(`[]`)}, {Name: "sync_tasks", Rows: json.RawMessage(`[]`)}, {Name: "entitlements", Rows: json.RawMessage(`[]`)}}}
	names := []string{"orders", "sync_tasks", "entitlements", "external_licensing_connections", "product_licensing_bindings", "external_plan_mappings"}
	if _, err := snapshotEntries(base, names); err != nil {
		t.Fatal("legacy archive rejected", err)
	}
	for _, table := range []SnapshotTable{{Name: "sync_tasks", Rows: json.RawMessage(`[{"Provider":"custom_http"}]`)}, {Name: "orders", Rows: json.RawMessage(`[{"EntitlementSnapshot":{"external_licensing":{"connection_id":"saved"}}}]`)}, {Name: "entitlements", Rows: json.RawMessage(`[{"Snapshot":{"external_licensing":{"connection_id":"saved"}}}]`)}} {
		bad := base
		bad.Tables = append([]SnapshotTable{}, base.Tables...)
		for i := range bad.Tables {
			if bad.Tables[i].Name == table.Name {
				bad.Tables[i] = table
			}
		}
		if _, err := snapshotEntries(bad, names); err == nil {
			t.Fatalf("incomplete external archive accepted for %s", table.Name)
		}
	}
	partial := base
	partial.Tables = append(append([]SnapshotTable{}, base.Tables...), SnapshotTable{Name: "external_licensing_connections", Rows: json.RawMessage(`[{"ID":"saved"}]`)})
	if _, err := snapshotEntries(partial, names); err == nil {
		t.Fatal("partially missing external tables accepted")
	}
}
