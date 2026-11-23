package automation

import (
	"context"
	"encoding/json"
	"errors"
	"litepan/internal/store"
	"litepan/internal/strm"
	"testing"

	"litepan/internal/domain"
	"litepan/internal/eventbus"
	"litepan/internal/mediaorganize"
)

type rejectReview struct{ calls int }

func (*rejectReview) Available() bool { return true }

func (r *rejectReview) ReviewStep(context.Context, string, map[string]any) (string, error) {
	r.calls++
	return "", errors.New("需要人工检查")
}

func TestAssistantPlanWithoutRules(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, store.Options{Memory: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	st := store.New(db)
	aid, err := st.Accounts.Create(ctx, &domain.Account{Name: "drive", DriverType: "localfs", IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	org := &domain.MediaOrganizeTask{ID: "o", TaskName: "movies", AccountID: aid, Config: mustJSON(map[string]any{"target_directory_id": "in", "target_directory": "/in", "target_root": "/movies"})}
	if err = st.MediaOrganizeTasks.Create(ctx, org); err != nil {
		t.Fatal(err)
	}
	for _, scan := range []domain.StrmTask{{Name: "movies", AccountID: aid, Path: "/movies", ParentID: "lib", Recursive: true}, {Name: "other", AccountID: aid, Path: "/movies2", Recursive: true}} {
		if _, err = st.StrmTasks.Create(ctx, &scan); err != nil {
			t.Fatal(err)
		}
	}
	reviewer := &rejectReview{}
	s := New(Options{Reviewer: reviewer, Receipts: st.AssistantReceipts, Organize: mediaorganize.NewService(mediaorganize.ServiceOptions{Repo: st.MediaOrganizeTasks}), Strm: strm.NewService(strm.ServiceOptions{Repo: st.StrmTasks})})
	plans, err := s.AssistantPlans(ctx)
	if err != nil || len(plans) != 1 {
		t.Fatalf("plans %v, err %v", plans, err)
	}
	p := plans[0]
	if p.Path != "/in" || p.Library != "/movies" {
		t.Fatal(p)
	}
	s.SetStartupGate(make(chan struct{}))
	run := func(id string, p AssistantPlan) domain.AssistantReceipt {
		t.Helper()
		raw := string(mustJSON(p))
		if err = st.OfflineDownloads.Upsert(ctx, &domain.OfflineDownloadTaskRecord{TaskID: id, Status: "success", AccountID: aid, AIPlan: raw}); err != nil {
			t.Fatal(err)
		}
		s.onOfflineDownloadCompleted(ctx, eventbus.OfflineDownloadCompleted{TaskID: id, AIPlan: raw})
		if len(s.pendingRuns) != 1 {
			t.Fatal(s.pendingRuns)
		}
		job := s.takePendingRunLocked()
		s.runRule(*job)
		s.runRule(*job)
		rows, err := s.AssistantHistory(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.TaskID == id {
				var receipt domain.AssistantReceipt
				if err = json.Unmarshal(r.Receipt, &receipt); err != nil {
					t.Fatal(err)
				}
				return receipt
			}
		}
		t.Fatal("missing job history")
		return domain.AssistantReceipt{}
	}
	receipt := run("a", p)
	if receipt.Status != "failed" || reviewer.calls != 1 || len(receipt.Steps) != 1 {
		t.Fatal(receipt)
	}
	p.Version = "stale"
	receipt = run("b", p)
	if receipt.Status != "failed" || reviewer.calls != 1 {
		t.Fatal("stale plan executed")
	}
}

func TestAssistantToolFailuresCannotBeOverridden(t *testing.T) {
	r := &rejectReview{}
	s := New(Options{Reviewer: r})
	for _, step := range []map[string]any{{"status": "failed", "success": false}, {"status": "partial", "success": true}, {"status": "success", "success": true, "data": map[string]any{"last_scan_status": "stopped"}}, {"status": "success", "success": true, "data": map[string]any{"failed": 1, "last_scan_status": "ok"}}} {
		if err := s.reviewReceipt(context.Background(), "strm", step); err == nil {
			t.Fatal(step)
		}
	}
	if r.calls != 0 {
		t.Fatal("hard failure delegated to AI")
	}
}

func TestTypedSublibraryDoesNotUseLocalGroupAsCloudPath(t *testing.T) {
	s := &Service{}
	o := &domain.MediaOrganizeTask{ID: "o", AccountID: 3, Config: mustJSON(map[string]string{"target_directory": "/in", "target_directory_id": "in", "target_root": "/media", "target_root_id": "media"})}
	st := &domain.StrmTask{ID: 2, AccountID: 3, Path: "/media/B", ParentID: "cloud-B", GroupDir: "剧集", OutputFolder: "云盘三", Recursive: true}
	p, ok := s.matchPlan(o, st)
	if !ok || p.Library != "/media/B" || p.TargetID != "cloud-B" || p.MediaType != "tv" || p.LocalGroup != "剧集/云盘三" {
		t.Fatal(p)
	}
	st.Name = "电影"
	if _, ok = s.matchPlan(o, st); ok {
		t.Fatal("conflicting classification allowed")
	}
	st.Name = ""
	st.AccountID = 4
	if _, ok = s.matchPlan(o, st); ok {
		t.Fatal("cross-account route allowed")
	}
}
