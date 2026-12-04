package automation

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"litepan/internal/domain"
)

const assistantSource = "ai_chat"

type StepReviewer interface {
	Available() bool
	ReviewStep(context.Context, string, map[string]any) (string, error)
}

// Negative scheduler slot serializes one-shot plans with ordinary rule runs.
const assistantQueueSlot int64 = -1

type AssistantRoute struct {
	OrganizeID string `json:"organize_id"`
	StrmID     int64  `json:"strm_id"`
}
type AssistantPlan struct {
	AssistantRoute
	Work       domain.MediaIdentity `json:"work"`
	MediaType  string               `json:"media_type"`
	LocalGroup string               `json:"local_group"`
	TargetID   string               `json:"target_id"`
	StageID    string               `json:"stage_id,omitempty"`
	Resource   string               `json:"resource,omitempty"`
	AccountID  int64                `json:"account_id"`
	ParentID   string               `json:"parent_id"`
	Path       string               `json:"path"`
	Library    string               `json:"library"`
	Name       string               `json:"name"`
	Steps      []string             `json:"steps"`
	Version    string               `json:"version"`
}

func (r AssistantRoute) actions() []RuleAction {
	return []RuleAction{
		{Type: domain.AutomationActionCacheClear},
		{Type: domain.AutomationActionOrganize, Params: map[string]any{"task_id": r.OrganizeID, "max_risk_percent": 0}},
		{Type: domain.AutomationActionStrm, Params: map[string]any{"task_id": r.StrmID, "run_mode": domain.StrmRunModeAuto}},
		{Type: domain.AutomationActionStrmScrape, Params: map[string]any{"task_id": r.StrmID, "write_mode": "missing_only", "failure_policy": strmScrapeFailurePolicyAnyFailed}},
	}
}

func (s *Service) AssistantPlans(ctx context.Context) ([]AssistantPlan, error) {
	orgs, err := s.organize.ListTasks(ctx)
	if err != nil {
		return nil, err
	}
	strms, err := s.strm.ListTasks(ctx)
	if err != nil {
		return nil, err
	}
	out := []AssistantPlan{}
	for _, o := range orgs {
		for _, st := range strms {
			if p, ok := s.matchPlan(o, st); ok {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func (s *Service) AssistantPlan(ctx context.Context, route AssistantRoute) (AssistantPlan, error) {
	o, err := s.organize.GetTask(ctx, route.OrganizeID)
	if err != nil {
		return AssistantPlan{}, err
	}
	st, err := s.strm.GetTask(ctx, route.StrmID)
	if err != nil {
		return AssistantPlan{}, err
	}
	p, ok := s.matchPlan(o, st)
	if !ok {
		return AssistantPlan{}, domain.Errorf(domain.CodeValidation, "当前任务不再匹配，请重新搜索生成入库计划")
	}
	return p, nil
}

func (s *Service) matchPlan(o *domain.MediaOrganizeTask, st *domain.StrmTask) (AssistantPlan, bool) {
	if o == nil || st == nil || o.AccountID <= 0 || o.AccountID != st.AccountID || st.Status == domain.StrmStatusPaused || st.Status == domain.StrmStatusError {
		return AssistantPlan{}, false
	}
	cfg := decodeMap(o.Config)
	p := AssistantPlan{AssistantRoute: AssistantRoute{o.ID, st.ID}, Name: o.TaskName + " / " + st.Name, AccountID: o.AccountID, Path: anyString(cfg["target_directory"]), ParentID: anyString(cfg["target_directory_id"]), Library: anyString(cfg["target_root"])}
	if p.ParentID == "" || normalizePath(p.Path) == "/" {
		return AssistantPlan{}, false
	}
	p.TargetID = anyString(cfg["target_root_id"])
	if p.Library == "" || anyString(cfg["action_type"]) == "rename" {
		p.Library, p.TargetID = p.Path, p.ParentID
	}
	scope, dest := normalizePath(st.Path), normalizePath(p.Library)
	if !st.Recursive {
		return AssistantPlan{}, false
	}
	switch {
	case scope == dest:
		p.TargetID = st.ParentID
	case strings.HasPrefix(scope, strings.TrimRight(dest, "/")+"/"):
		p.Library, p.TargetID = st.Path, st.ParentID // A typed STRM sublibrary below a common organize root.
	case strings.HasPrefix(dest, strings.TrimRight(scope, "/")+"/"):
	default:
		return AssistantPlan{}, false
	}
	p.LocalGroup = strings.Trim(strings.Trim(st.GroupDir, "/")+"/"+strings.Trim(st.OutputFolder, "/"), "/")
	p.MediaType = libraryKind(anyString(cfg["media_type"]), p.Library, st.GroupDir, st.OutputFolder, st.Name)
	if p.MediaType == "" || p.TargetID == "" || normalizePath(p.Library) == "/" {
		return AssistantPlan{}, false
	}
	p.Steps = []string{"刷新本次转存目录缓存", "按确认的 TMDB 身份核对并整理到 " + p.Library + "（不覆盖）", "仅为本次文件生成 STRM：" + st.Name + "（" + scope + "）", "仅刮削本次作品，读回 NFO 核对类型与 ID"}
	p.Version = fmt.Sprintf("%x", sha256.Sum256(mustJSON([]any{p, cfg, st.ParentID, st.OutputFolder, st.GroupDir, st.Extensions, st.SyncMetadata, st.ExcludeDirKeywords, st.ExcludeFileKeywords})))
	return p, true
}

var movieLibrary = regexp.MustCompile(`(?i)电影|電影|(?:^|[^a-z])(?:movies?|films?)(?:$|[^a-z])`)
var tvLibrary = regexp.MustCompile(`(?i)剧集|劇集|电视剧|電視劇|(?:^|[^a-z])(?:tv(?:shows?)?|series|shows?)(?:$|[^a-z])`)

func libraryKind(config string, labels ...string) string {
	movie, tv := config == "movie", config == "tv"
	for _, l := range labels {
		movie = movie || movieLibrary.MatchString(l)
		tv = tv || tvLibrary.MatchString(l)
	}
	if movie == tv {
		return ""
	}
	if movie {
		return "movie"
	}
	return "tv"
}

func (s *Service) AssistantHistory(ctx context.Context) ([]domain.AssistantHistoryItem, error) {
	return s.receipts.Recent(ctx)
}

// Review only coarse, explicitly allowed receipt fields. Never send provider state, URLs or paths to the model.
func (s *Service) reviewReceipt(ctx context.Context, stage string, step map[string]any) error {
	if step["status"] != "success" || step["success"] != true {
		return fmt.Errorf("%s", anyString(step["message"]))
	}
	if s.reviewer == nil {
		return fmt.Errorf("AI 核验服务不可用")
	}
	data, _ := step["data"].(map[string]any)
	metrics := map[string]any{"status": "success"}
	for _, key := range []string{"total", "done", "skipped", "failed", "abnormal_skipped", "seconds", "scanned", "generated", "updated", "removed"} {
		if v, ok := data[key]; ok {
			metrics[key] = anyInt(v)
		}
	}
	if summary, ok := data["summary"].(map[string]any); ok {
		for _, k := range []string{"total", "failed", "renamed", "moved", "skipped", "pending"} {
			metrics[k] = anyInt(summary[k])
		}
	}
	if anyInt(metrics["failed"]) > 0 || anyInt(metrics["abnormal_skipped"]) > 0 || anyInt(metrics["pending"]) > 0 || stage == domain.AutomationActionStrm && data["last_scan_status"] != "ok" {
		return fmt.Errorf("工具回执异常，已停止：%s", anyString(step["message"]))
	}
	reason, err := s.reviewer.ReviewStep(ctx, stage, metrics)
	if err == nil {
		step["ai_review"] = reason
	}
	return err
}

// The immutable approved plan travels with the offline task, including across native polling restarts.
func (s *Service) runAssistant(ctx context.Context, job queuedRun) {
	receipt := domain.AssistantReceipt{Status: "running", Message: "准备核验转存结果"}
	claimed, err := s.receipts.Claim(ctx, job.taskID, receipt)
	if err != nil {
		s.log.Warn("无法领取 AI 入库任务", "err", err)
	}
	if !claimed || err != nil {
		return
	}
	var approved AssistantPlan
	if err = json.Unmarshal([]byte(job.plan), &approved); err == nil {
		err = s.runAssistantSteps(ctx, job.taskID, approved, &receipt)
	}
	if err != nil {
		receipt.Status = "failed"
		receipt.Message = err.Error()
	} else {
		receipt.Status = "success"
		receipt.Message = "全部步骤已执行并通过 AI 核验"
	}
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.receipts.Save(final, job.taskID, receipt); err != nil {
		s.log.Warn("保存 AI 入库结果失败", "err", err)
	}
}

func (s *Service) runAssistantSteps(ctx context.Context, id string, approved AssistantPlan, receipt *domain.AssistantReceipt) error {
	actions := prepareActions(approved.actions())
	var mediaIDs []domain.OrganizedMedia
	var generated []domain.GeneratedMedia
	for i := -1; i < len(actions); i++ {
		stage, name := "transfer", "转存完成"
		if i >= 0 {
			stage = actions[i].Type
			name = actionDisplayName(actions[i].RuleAction)
		}
		receipt.Message = "执行并核验：" + name
		if err := s.receipts.Save(ctx, id, *receipt); err != nil {
			return err
		}
		p, err := s.AssistantPlan(ctx, approved.AssistantRoute)
		if err != nil {
			return err
		}
		if p.Version != approved.Version {
			return fmt.Errorf("任务配置已更改，请重新确认")
		}
		if s.reviewer == nil || !s.reviewer.Available() {
			return fmt.Errorf("AI 核验服务未启用")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		step := map[string]any{"success": true, "status": "success", "message": "网盘已回报转存成功"}
		if i >= 0 {
			switch stage {
			case domain.AutomationActionOrganize:
				reviewer, ok := s.reviewer.(domain.IngestFileReviewer)
				if !ok || approved.Work.ID == "" || approved.Work.Kind != p.MediaType || approved.StageID == "" || approved.StageID == p.ParentID {
					return fmt.Errorf("缺少限定目录或作品身份，已停止")
				}
				mediaIDs, err = s.organize.OrganizeIngest(ctx, p.OrganizeID, p.AccountID, approved.StageID, p.TargetID, approved.Work, approved.Resource, reviewer)
				step = ingestStep("已按 TMDB 身份整理", len(mediaIDs), approved.Work, err)
			case domain.AutomationActionStrm:
				generated, err = s.strm.GenerateIngest(ctx, p.StrmID, p.AccountID, p.Library, mediaIDs)
				step = ingestStep("已生成本次文件的 STRM", len(generated), approved.Work, err)
				if err == nil {
					step["data"].(map[string]any)["last_scan_status"] = "ok"
				}
			case domain.AutomationActionStrmScrape:
				err = s.strmScrape.ScrapeIdentity(ctx, p.StrmID, p.AccountID, generated, approved.Work)
				step = ingestStep("NFO 类型和 ID 读回一致", len(mediaIDs), approved.Work, err)
			default:
				step = s.executeAction(ctx, actions[i], actions[i+1:])
			}
		}

		err = s.reviewReceipt(ctx, stage, step)
		step["name"] = name
		step["index"] = i + 1
		if err != nil {
			step["status"], step["success"], step["message"] = "failed", false, err.Error()
		}
		receipt.Steps = append(receipt.Steps, step)
		if err != nil {
			return fmt.Errorf("%s：%w", name, err)
		}
	}
	return nil
}

func ingestStep(message string, count int, w domain.MediaIdentity, err error) map[string]any {
	if err != nil {
		return map[string]any{"status": "failed", "success": false, "message": err.Error()}
	}
	return map[string]any{"status": "success", "success": true, "message": fmt.Sprintf("%s：%s · %s/%s（%d 个文件）", message, w.Title, w.Kind, w.ID, count), "data": map[string]any{"done": count}}
}
