package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fakeClient(fn func(*http.Request) string) *Client {
	return &Client{HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(fn(r)))}, nil
	})}}
}

func TestProviderProtocols(t *testing.T) {
	ctx := context.Background()
	p := Provider{Protocol: "openai", Capability: "chat", BaseURL: "https://api.deepseek.com/v1", Model: "test-model", Key: "private-key"}
	c := fakeClient(func(r *http.Request) string {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer private-key" {
			t.Fatal("incorrect authenticated chat request")
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body["tools"].([]any)) != 1 {
			t.Fatal("tools missing")
		}
		return `{"choices":[{"message":{"content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"query_system","arguments":"{\"area\":\"overview\"}"}}]}}]}`
	})
	answer, err := c.Chat(ctx, p, []Message{{Role: "user", Content: "test"}}, []Tool{{Name: "query_system", Description: "test", Parameters: map[string]any{"type": "object"}}})
	if err != nil || len(answer.ToolCalls) != 1 {
		t.Fatal(answer, err)
	}
	p.Protocol = "anthropic"
	p.BaseURL = "https://api.anthropic.com/v1"
	c = fakeClient(func(r *http.Request) string {
		if r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "" || r.Header.Get("x-api-key") != "private-key" {
			t.Fatal("Claude auth or path incorrect")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["system"] == nil {
			t.Fatal("missing Claude system")
		}
		return `{"stop_reason":"tool_use","content":[{"type":"text","text":"checking"},{"type":"tool_use","id":"t1","name":"query_system","input":{"area":"overview"}}]}`
	})
	answer, err = c.Chat(ctx, p, []Message{{Role: "system", Content: "system"}, {Role: "user", Content: "test"}}, nil)
	if err != nil || answer.Content != "checking" || answer.ToolCalls[0].Function.Name != "query_system" {
		t.Fatal(answer, err)
	}
}

func TestModelDiscoveryAndMultimodalProtocols(t *testing.T) {
	p := Provider{Protocol: "openai", Capability: "chat", BaseURL: "https://api.example.com/v1", Model: "chat", Key: "secret"}
	c := fakeClient(func(r *http.Request) string {
		if r.Method != "GET" || r.URL.Path != "/v1/models" {
			t.Fatal("catalog request")
		}
		return `{"data":[{"id":"chat","context_length":65536},{"id":"vision","display_name":"Vision","context_window":"unknown","max_input_tokens":16000},{"id":"chat"}]}`
	})
	models, err := c.Models(context.Background(), p)
	if err != nil || len(models) != 2 || models[1].Name != "Vision" || models[0].ContextWindow != 65536 || models[1].ContextWindow != 16000 {
		t.Fatal(models, err)
	}
	for _, protocol := range []string{"openai", "anthropic"} {
		p.Protocol = protocol
		c = fakeClient(func(r *http.Request) string {
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Fatal("wire JSON")
			}
			messages := body["messages"].([]any)
			parts := messages[0].(map[string]any)["content"].([]any)
			if len(parts) != 2 {
				t.Fatal("missing image")
			}
			if protocol == "openai" {
				if parts[1].(map[string]any)["type"] != "image_url" {
					t.Fatal("OpenAI image wire")
				}
				return `{"choices":[{"message":{"role":"assistant","content":"image seen"}}]}`
			}
			if parts[1].(map[string]any)["type"] != "image" {
				t.Fatal("Claude image wire")
			}
			return `{"content":[{"type":"text","text":"image seen"}]}`
		})
		if _, err := c.Chat(context.Background(), p, []Message{{Role: "user", Content: "inspect", Images: []Image{{MIME: "image/png", Data: []byte("png")}}}}, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestChatContextRejection(t *testing.T) {
	for _, tc := range []struct {
		protocol string
		status   int
		body     string
		want     bool
	}{
		{"openai", 400, `{"error":{"code":"context_length_exceeded","message":"private-echo"}}`, true},
		{"anthropic", 400, `{"error":{"type":"invalid_request_error","message":"prompt is too long: private-echo"}}`, true},
		{"openai", 422, `{"error":{"code":400,"message":"This model's maximum context length is 8192 tokens"}}`, true},
		{"openai", 400, `{"error":{"message":"invalid tool private-echo"}}`, false},
		{"openai", 413, "request too large", false},
		{"anthropic", 429, `{"error":{"message":"prompt is too long"}}`, false},
		{"openai", 503, `{"error":{"code":"context_length_exceeded"}}`, false},
		{"openai", 200, `{"choices":[{"finish_reason":"length","message":{"content":"partial"}}]}`, false},
		{"anthropic", 200, `{"stop_reason":"max_tokens","content":[]}`, false},
	} {
		p := Provider{Protocol: tc.protocol, Capability: "chat", Model: "test", BaseURL: "https://api.example.com"}
		c := &Client{HTTP: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}}
		_, err := c.Chat(context.Background(), p, []Message{{Role: "user", Content: "question"}}, nil)
		if err == nil || errors.Is(err, ErrContextLength) != tc.want || strings.Contains(err.Error(), "private-echo") {
			t.Errorf("unexpected error for %s %d: %v", tc.protocol, tc.status, err)
		}
	}
}

func TestImageProtocolAndDownloadRetry(t *testing.T) {
	p := Provider{Protocol: "dashscope", Capability: "image", BaseURL: "https://api.example.com/v1", Model: "image-model", Key: "private-test-key"}
	const signedURL = "https://cdn.example.com/image.png?token=fixture"
	var creates, downloads int
	c := &Client{HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		switch r.Method {
		case http.MethodPost:
			creates++
			if !strings.HasSuffix(r.URL.Path, "/image-generation/generation") || r.Header.Get("Authorization") != "Bearer "+p.Key || r.Header.Get("X-DashScope-Async") != "" {
				t.Fatal("unexpected image request")
			}
			response := `{"output":{"choices":[{"message":{"content":[{"image":"` + signedURL + `"}]}}]}}`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
		case http.MethodGet:
			downloads++
			if r.URL.String() != signedURL || r.Header.Get("Authorization") != "" {
				t.Fatal("invalid signed image download")
			}
			if downloads == 1 {
				return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("image bytes"))}, nil
		default:
			t.Fatal("unexpected method")
			return nil, nil
		}
	})}}
	data, url, err := c.Image(context.Background(), p, "prompt", "")
	if err != nil || len(data) != 0 || url != signedURL {
		t.Fatalf("image response: %s %v", url, err)
	}
	data, err = c.FetchMedia(context.Background(), url, 100)
	if err != nil || string(data) != "image bytes" || creates != 1 || downloads != 2 {
		t.Fatalf("image download: %v, submissions %d, downloads %d", err, creates, downloads)
	}
}

func TestImageRejectionAndSafeErrors(t *testing.T) {
	calls := 0
	c := &Client{HTTP: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader("upstream-secret"))}, nil
	})}}
	p := Provider{Protocol: "dashscope", Capability: "video", BaseURL: "https://api.example.com/v1", Model: "old"}
	if _, err := c.Models(context.Background(), p); err == nil || calls != 0 {
		t.Fatal("removed capability accepted")
	}
	p.Capability = "image"
	_, _, err := c.Image(context.Background(), p, "prompt", "")
	if err == nil || strings.Contains(err.Error(), "upstream-secret") || calls != 1 {
		t.Fatal("unexpected generation failure", err, calls)
	}
	_, err = c.FetchMedia(context.Background(), "https://cdn.example.com/image", 100)
	if err == nil || strings.Contains(err.Error(), "upstream-secret") || calls != 2 {
		t.Fatal("unexpected download failure", err, calls)
	}
}

func TestRejectPrivateOrCredentialedDestinations(t *testing.T) {
	for _, raw := range []string{"http://api.example.com/v1", "https://localhost/v1", "https://127.0.0.1/v1", "https://10.1.2.3/v1", "https://169.254.169.254/v1", "https://100.64.0.1/v1", "https://[::1]/v1", "https://user:pass@example.com/v1", "https://api.example.com/v1?key=secret", "https://internal.local/v1"} {
		if ValidateURL(raw) == nil {
			t.Fatal("unsafe destination accepted", raw)
		}
	}
	if ValidateURL("https://api.example.com/v1") != nil {
		t.Fatal("valid provider rejected")
	}
}
