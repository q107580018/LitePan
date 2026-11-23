package aiorganize

import (
	"context"
	"net/http"
	"testing"
)

func TestAssistantDecisionsAreBounded(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		reply string
		valid bool
	}{{`{"pick":1,"reply":"匹配"}`, true}, {`{"pick":2,"reply":"越界"}`, false}, {`{"reply":"ok","url":"http://example.invalid"}`, false}, {`{"query":"再次搜索","reply":"loop"}`, false}} {
		s := newTestService(t, func(*http.Request) (*http.Response, error) { return chatHTTPResponse(t, tt.reply), nil })
		_, err := s.Assistant(ctx, AssistantInput{Turns: []AssistantTurn{{Role: "user", Text: "帮我找影片"}}, Candidates: []AssistantCandidate{{Title: "影片"}}})
		if (err == nil) != tt.valid {
			t.Errorf("%s: %v", tt.reply, err)
		}
	}
}
func TestReviewRequiresExplicitVerdict(t *testing.T) {
	for _, reply := range []string{`{"reason":"ok"}`, `{"proceed":false,"reason":"证据不足"}`, `{"proceed":true,"reason":""}`} {
		s := newTestService(t, func(*http.Request) (*http.Response, error) { return chatHTTPResponse(t, reply), nil })
		if _, err := s.ReviewStep(context.Background(), "transfer", nil); err == nil {
			t.Fatal(reply)
		}
	}
}
