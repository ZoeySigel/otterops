package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ZoeySigel/otterops/internal/engine"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeepSeekEvidenceBoundary(t *testing.T) {
	for _, raw := range []bool{true, false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Messages []Record
				Tools    []Record
				Thinking struct{ Type string }
				Limit    int                   `json:"max_tokens"`
				Format   struct{ Type string } `json:"response_format"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				return
			}
			if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer fake" || req.Thinking.Type != "disabled" || req.Limit != 320 {
				t.Error("invalid provider request")
			}
			encoded, _ := json.Marshal(req.Messages)
			if strings.Contains(string(encoded), "forbidden") {
				t.Error("unrelated evidence sent")
			}
			msg := Record{"role": "assistant"}
			if len(req.Tools) > 0 {
				if len(req.Tools) != 1 || !strings.Contains(fmt.Sprint(req.Tools), "inspect_window") {
					t.Error("unexpected tools")
				}
				msg["tool_calls"] = []Record{{"id": "a", "type": "function", "function": Record{"name": "inspect_window", "arguments": "{}"}}}
			} else {
				if req.Format.Type != "json_object" || len(req.Messages) != 4 {
					t.Error("missing structured answer contract")
					return
				}
				content := fmt.Sprint(req.Messages[3]["content"])
				if !strings.Contains(content, "apis") || strings.Contains(content, "reference") == raw || strings.Contains(content, "candidates") == raw {
					t.Error("wrong evidence tier")
				}
				msg["content"] = `{"Root":"api","Summary":"replica loss","Citations":["inspect_window"]}`
			}
			json.NewEncoder(w).Encode(Record{"model": "deepseek-flash", "choices": []Record{{"message": msg}}, "usage": Usage{Input: 100, Cached: 50, Output: 30, Total: 130}})
		}))
		settled := 0
		o := Options{Model: "deepseek-flash", Base: srv.URL, Key: "fake", Raw: raw, Window: Record{"apis": []int{2, 1, 1, 2, 1}}, Evidence: Record{"search_logs": "forbidden"}, Reserve: func(size, limit int) (func(Usage), error) {
			return func(u Usage) { settled++ }, nil
		}}
		rep := Investigate(context.Background(), o, engine.Finding{Ranking: []engine.Candidate{{Service: "api"}}}, []Book{{Service: "api"}}, func(Event) {})
		srv.Close()
		if rep.Mode != "model" || settled != 2 || rep.Tokens != 260 || len(rep.Usage) != 2 {
			t.Fatalf("unexpected report %+v", rep)
		}
	}
}

func TestTools(t *testing.T) {
	for _, tool := range []string{"inspect_queue", "shell", "invented"} {
		n := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n++
			if n == 1 {
				fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"a","function":{"name":"%s","arguments":"{}"}}]}}]}`, tool)
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"Root\":\"worker\",\"Summary\":\"observed\",\"Citations\":[\"inspect_queue\"]}"}}]}`)
		}))
		o := Options{Base: srv.URL, Key: "test", Model: "test"}
		report := Investigate(context.Background(), o, engine.Finding{}, []Book{{Service: "worker"}}, func(Event) {})
		srv.Close()
		if (report.Mode == "model") != (tool == "inspect_queue") {
			t.Fatalf("%s: %+v", tool, report)
		}
	}
}
