package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"litepan/internal/aiorganize"
	"litepan/internal/automation"
	"litepan/internal/domain"
	"litepan/internal/offlinedownload"
)

type assistantTicket struct {
	plan                     automation.AssistantPlan
	link, preparation, owner string
	fileIDs                  []string
	expires                  time.Time
}

type assistantTickets struct {
	mu    sync.Mutex
	items map[string]assistantTicket
}

func (t *assistantTickets) add(v assistantTicket) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.items == nil {
		t.items = make(map[string]assistantTicket)
	}
	for k, ticket := range t.items {
		if !ticket.expires.After(time.Now()) {
			delete(t.items, k)
		}
	}
	if len(t.items) >= 128 {
		return "", domain.Errorf(domain.CodeValidation, "待确认计划过多，请稍后再试")
	}
	key := uuid.NewString()
	t.items[key] = v
	return key, nil
}

func (t *assistantTickets) take(key, owner string) (assistantTicket, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.items[key]
	if !ok || v.owner != owner {
		return assistantTicket{}, false
	}
	delete(t.items, key)
	return v, v.expires.After(time.Now())
}

func assistantOwner(r *http.Request) string {
	s := adminSessionFromContext(r.Context())
	return s.Username + "/" + s.Generation + "/" + s.CreatedAt
}

func (h *Handler) assistantChat(w http.ResponseWriter, r *http.Request) {
	var in aiorganize.AssistantInput
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	out, err := h.aiOrganize.Assistant(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, out)
}

func assistantLinkMode(raw string, c offlinedownload.Capabilities) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ""
	}
	switch u.Scheme {
	case "magnet", "ed2k":
		if c.SupportsURLs && slices.Contains(c.URLSchemes, u.Scheme) {
			return "url"
		}
	case "https", "http":
		if c.SupportsShareLinks && u.Port() == "" {
			host := strings.ToLower(u.Hostname())
			for _, h := range c.ShareLinkHosts {
				h = strings.ToLower(strings.TrimSpace(h))
				if h != "" && (host == h || strings.HasSuffix(host, "."+h)) {
					return "share"
				}
			}
		}
	}
	return ""
}

func (h *Handler) assistantRoutes(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.automation != nil && h.accountSvc != nil && h.offlineDownloads != nil) {
		return
	}
	ctx := r.Context()
	plans, err := h.automation.AssistantPlans(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	type accountOption struct {
		Name string                       `json:"account_name"`
		Caps offlinedownload.Capabilities `json:"capabilities"`
	}
	type option struct {
		automation.AssistantPlan
		accountOption
	}
	accounts := map[int64]accountOption{}
	out := []option{}
	for _, p := range plans {
		a, ok := accounts[p.AccountID]
		if !ok {
			view, err := h.accountSvc.Get(ctx, p.AccountID)
			if err == nil && view.Account.IsActive {
				if caps, err := h.offlineDownloads.Capabilities(ctx, p.AccountID); err == nil {
					a = accountOption{view.Account.Name, caps}
				}
			}
			accounts[p.AccountID] = a
		}
		if a.Caps.SupportsShareLinks || a.Caps.SupportsURLs {
			out = append(out, option{p, a})
		}
	}
	writeOK(w, out)
}
func (h *Handler) assistantHistory(w http.ResponseWriter, r *http.Request) {
	if !ensureServiceReady(w, h.automation != nil) {
		return
	}
	out, err := h.automation.AssistantHistory(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, out)
}

func (h *Handler) assistantPreview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TMDBID    string                    `json:"tmdb_id"`
		MediaType string                    `json:"media_type"`
		Resource  string                    `json:"resource"`
		Route     automation.AssistantRoute `json:"route"`
		Link      string                    `json:"link"`
		Passcode  string                    `json:"passcode"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if !ensureServiceReady(w, h.automation != nil && h.offlineDownloads != nil) {
		return
	}
	if !h.aiOrganize.Available() {
		writeErr(w, domain.Errorf(domain.CodeValidation, "请先启用 AI"))
		return
	}
	ctx := r.Context()
	plan, err := h.automation.AssistantPlan(ctx, in.Route)
	if err != nil {
		writeErr(w, err)
		return
	}
	if plan.MediaType != in.MediaType || len(in.Resource) > 1200 {
		writeErr(w, domain.Errorf(domain.CodeValidation, "所选库类型与作品不匹配，或资源标题过长"))
		return
	}
	plan.Work, err = h.mediaOrganize.ResolveIdentity(ctx, in.TMDBID, in.MediaType)
	if err != nil {
		writeErr(w, err)
		return
	}
	plan.Resource = in.Resource
	caps, err := h.offlineDownloads.Capabilities(ctx, plan.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	ticket := assistantTicket{plan: plan, link: in.Link, expires: time.Now().Add(5 * time.Minute), owner: assistantOwner(r)}
	var names []string
	switch assistantLinkMode(in.Link, caps) {
	case "url":
	case "share":
		prep, err := h.offlineDownloads.PrepareShare(ctx, offlinedownload.PrepareShareParams{AccountID: plan.AccountID, Link: in.Link, Passcode: in.Passcode})
		if err != nil {
			writeErr(w, err)
			return
		}
		ticket.preparation = prep.PreparationID
		for _, f := range prep.Files {
			if f.Wanted {
				ticket.fileIDs = append(ticket.fileIDs, f.ID)
				if len(names) < 5 {
					names = append(names, f.Name)
				}
			}
		}
		if len(ticket.fileIDs) == 0 {
			writeErr(w, domain.Errorf(domain.CodeValidation, "分享中没有默认可转存条目"))
			return
		}
	default:
		writeErr(w, domain.Errorf(domain.CodeValidation, "所选网盘不支持这条资源链接"))
		return
	}
	token, err := h.assistantTickets.add(ticket)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"token": token, "plan": plan, "files": names, "count": len(ticket.fileIDs)})
}

func (h *Handler) assistantConfirm(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	t, ok := h.assistantTickets.take(in.Token, assistantOwner(r))
	if !ok {
		writeErr(w, domain.Errorf(domain.CodeValidation, "计划已过期或已提交，请重新预览"))
		return
	}
	p, err := h.automation.AssistantPlan(r.Context(), t.plan.AssistantRoute)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !h.aiOrganize.Available() || p.Version != t.plan.Version {
		writeErr(w, domain.Errorf(domain.CodeValidation, "AI 或任务设置已更改，请重新预览"))
		return
	}
	p.Work, p.Resource = t.plan.Work, t.plan.Resource
	// A private staging directory scopes even async downloads that do not return a file ID.
	stage := "LitePan-" + uuid.NewString()
	folder, err := h.files.CreateFolder(r.Context(), p.AccountID, p.ParentID, stage)
	if err != nil {
		writeErr(w, err)
		return
	}
	if folder == nil || folder.ID == "" || folder.ID == p.ParentID || folder.ID == p.TargetID || !folder.IsDir {
		writeErr(w, domain.Errorf(domain.CodeDriverError, "网盘未返回独立的转存目录"))
		return
	}
	p.StageID = folder.ID
	stagePath := path.Join(p.Path, stage)
	snapshot, err := json.Marshal(p)
	if err != nil {
		writeErr(w, err)
		return
	}
	var task *offlinedownload.Task
	if t.preparation != "" {
		task, err = h.offlineDownloads.AddShare(r.Context(), offlinedownload.AddShareParams{AIPlan: string(snapshot), AccountID: p.AccountID, PreparationID: t.preparation, FileIDs: t.fileIDs, TargetParentID: p.StageID, TargetDisplayPath: stagePath})
	} else {
		var tasks []offlinedownload.Task
		tasks, err = h.offlineDownloads.AddURLs(r.Context(), offlinedownload.AddURLParams{AIPlan: string(snapshot), AccountID: p.AccountID, URLs: []string{t.link}, TargetParentID: p.StageID, TargetDisplayPath: stagePath})
		if len(tasks) > 0 {
			task = &tasks[0]
		}
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	if task == nil {
		writeErr(w, domain.Errorf(domain.CodeDriverError, "转存未返回任务"))
		return
	}
	writeOK(w, map[string]any{"task_id": task.TaskID, "status": task.Status, "message": task.Message})
}
