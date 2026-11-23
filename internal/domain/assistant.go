package domain

import (
	"context"
	"encoding/json"
)

// AssistantReceipt is written separately from offline polling updates, so a stale
// transfer snapshot cannot erase a review or re-arm an already claimed plan.
type AssistantReceipt struct {
	Status  string           `json:"status"`
	Message string           `json:"message"`
	Steps   []map[string]any `json:"steps,omitempty"`
}
type AssistantHistoryItem struct {
	TaskID  string          `json:"task_id"`
	Name    string          `json:"name"`
	Path    string          `json:"path"`
	Status  string          `json:"status"`
	Message string          `json:"message"`
	Receipt json.RawMessage `json:"receipt,omitempty"`
}
type AssistantReceiptRepository interface {
	Claim(context.Context, string, AssistantReceipt) (bool, error)
	Save(context.Context, string, AssistantReceipt) error
	Recent(context.Context) ([]AssistantHistoryItem, error)
}

// MediaIdentity is resolved from a typed TMDB detail endpoint, never from model-generated IDs.
type MediaIdentity struct {
	ID       string      `json:"tmdb_id"`
	Kind     string      `json:"media_type"`
	Title    string      `json:"title"`
	Original string      `json:"original_title,omitempty"`
	Year     int         `json:"year,omitempty"`
	Seasons  map[int]int `json:"seasons,omitempty"`
}
type IngestFileEvidence struct {
	Index   int    `json:"index"`
	Path    string `json:"path"`
	Season  *int   `json:"season,omitempty"`
	Episode *int   `json:"episode,omitempty"`
}
type IngestFileVerdict struct {
	SeasonEvidence  string `json:"season_evidence,omitempty"`
	EpisodeEvidence string `json:"episode_evidence,omitempty"`
	Index           int    `json:"index"`
	Match           bool   `json:"match"`
	Evidence        string `json:"evidence"`
	Season          *int   `json:"season,omitempty"`
	Episode         *int   `json:"episode,omitempty"`
}
type IngestFileReviewer interface {
	VerifyIngestFiles(context.Context, MediaIdentity, string, []IngestFileEvidence) ([]IngestFileVerdict, error)
}

// OrganizedMedia is the executor's receipt. Dirs are relative to the selected cloud library.
type OrganizedMedia struct {
	ID, Name string
	Dirs     []string
	Size     int64
}
type GeneratedMedia struct{ ID, RelPath string }
