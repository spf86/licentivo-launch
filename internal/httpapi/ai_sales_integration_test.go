package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"licentivo-launch/internal/ai"
	"licentivo-launch/internal/app"
	"licentivo-launch/internal/httpapi"
)

// The provider selects tools. All ledger entries and workbook cells come from Launch.
func testAISalesExport(t *testing.T, a *testApp, admin *browser, productID, planID, environment string) {
	t.Helper()
	ctx := context.Background()
	filters := map[string]string{"from": "2026-01-03", "to": "2026-01-06", "time_zone": "Pacific/Kiritimati", "environment": environment, "currency": "USD", "plan_id": planID, "product_id": productID}
	query := url.Values{}
	for k, v := range filters {
		query.Set(k, v)
	}
	report := data[app.SalesReport](t, a.request("GET", "/api/v1/admin/sales?"+query.Encode(), nil, admin))
	if report.Metrics.Gross != 25000 || report.Metrics.Refunds != 10000 || report.Metrics.Reversals != 5000 || report.Metrics.Net != 10000 || len(report.Days) != 4 || report.Days[0].Date != "2026-01-03" || report.Days[0].Gross != 20000 || report.Days[3].Reversals != 5000 {
		t.Fatalf("unexpected dashboard baseline: %+v", report.Metrics)
	}
	query.Set("kind", "refund")
	expected := data[app.SalesTransactionPage](t, a.request("GET", "/api/v1/admin/sales/transactions?"+query.Encode(), nil, admin))
	if expected.Total != 1 || expected.Items[0].AmountMinor != 10000 {
		t.Fatal("missing refund fixture", expected)
	}
	var exported app.AIArtifactView
	var providerCalls int
	client := &ai.Client{HTTP: &http.Client{Transport: aiRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatal("unexpected endpoint", r.URL.Path)
		}
		providerCalls++
		var request struct {
			Messages []ai.Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		answer := ai.Message{Role: "assistant"}
		switch providerCalls {
		case 1:
			add := func(id, name string, args any) {
				call := ai.Call{ID: id, Type: "function"}
				call.Function.Name = name
				raw, err := json.Marshal(args)
				if err != nil {
					t.Fatal(err)
				}
				call.Function.Arguments = string(raw)
				answer.ToolCalls = append(answer.ToolCalls, call)
			}
			params := map[string]string{}
			for k, v := range filters {
				params[k] = v
			}
			params["area"] = "sales"
			add("summary", "query_system", params)
			params["area"], params["kind"] = "sales_transactions", "refund"
			add("ledger", "query_system", params)
			add("workbook", "generate_sales_report", map[string]any{"filename": "套餐销售核对", "filters": filters})
		case 2:
			var received []string
			for _, message := range request.Messages {
				if message.Role != "tool" {
					continue
				}
				received = append(received, message.ToolCallID)
				switch message.ToolCallID {
				case "summary":
					var result app.SalesReport
					if err := json.Unmarshal([]byte(message.Content), &result); err != nil || result.Metrics != report.Metrics || result.Query != report.Query || !slices.Equal(result.Days, report.Days) {
						t.Fatal("AI summary differs from dashboard", err)
					}
				case "ledger":
					var rows app.SalesTransactionPage
					if err := json.Unmarshal([]byte(message.Content), &rows); err != nil || rows.Total != expected.Total || !slices.Equal(rows.Items, expected.Items) {
						t.Fatal("AI refund ledger differs from dashboard", err)
					}
				case "workbook":
					if err := json.Unmarshal([]byte(message.Content), &exported); err != nil || exported.ID == "" {
						t.Fatal("export unavailable", message.Content)
					}
				}
			}
			if !slices.Equal(received, []string{"summary", "ledger", "workbook"}) {
				t.Fatal("missing sales tool results", received)
			}
			answer.Content = "已生成销售核对表"
		default:
			t.Fatal("unexpected model retry")
		}
		raw, err := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": answer}}})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}}
	svc, err := app.New(ctx, a.db, app.Config{PublicURL: "https://merchant.example", MasterKey: a.key, UploadDir: t.TempDir(), AIClient: client})
	if err != nil {
		t.Fatal(err)
	}
	api := &testApp{t: t, db: a.db, key: a.key, handler: httpapi.Handler(httpapi.Options{App: svc, PublicURL: "https://merchant.example", SecureCookies: true})}
	provider := data[app.AIProviderView](t, api.request("PUT", "/api/v1/admin/ai/providers", app.AIProviderInput{Name: "账本核对", Protocol: "openai", Capability: "chat", Model: "fixture", BaseURL: "https://model.example/v1", APIKey: "fixture", Enabled: true}, admin))
	conversation := data[app.AIConversationView](t, api.request("POST", "/api/v1/admin/ai/conversations", map[string]string{"provider_id": provider.ID}, admin))
	task := data[app.AITaskView](t, api.request("POST", "/api/v1/admin/ai/conversations/"+conversation.ID+"/messages", app.AIChatInput{Content: "核对退款并导出销售账本", RequestKey: newFixtureID(t)}, admin))
	if worked, err := svc.ProcessAI(ctx); err != nil || !worked || providerCalls != 2 || exported.TaskID != task.ID {
		t.Fatalf("export failed, calls %d, task %s, error %v", providerCalls, task.ID, err)
	}
	w := api.request("GET", exported.URL, nil, admin)
	api.expect(w, 200)
	file, err := ai.Extract(ctx, exported.Filename, w.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"时区\tPacific/Kiritimati", "币种\tUSD", "环境\t" + environment, "套餐筛选\t" + planID, "所选期间\t25000\t10000\t5000\t10000\t2\t1", "2026-01-03\t20000\t0\t0\t20000", "2026-01-06\t0\t0\t5000\t-5000"} {
		if !strings.Contains(file.Text, expected) {
			t.Errorf("workbook missing %q: %s", expected, file.Text)
		}
	}
	for _, day := range report.Days {
		line := fmt.Sprintf("%s\t%d\t%d\t%d\t%d\t%d\t%d", day.Date, day.Gross, day.Refunds, day.Reversals, day.Net, day.Orders, day.Customers)
		if !strings.Contains(file.Text, line) {
			t.Errorf("daily row differs from dashboard: %s", line)
		}
	}
}
