package mediaorganize

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"litepan/internal/domain"
	"litepan/internal/mediaorganize/moplan"
	"litepan/internal/mediaorganize/rules"
)

// ResolveIdentity checks the exact API namespace. Movie and TV IDs are not interchangeable.
func (s *Service) ResolveIdentity(ctx context.Context, id, kind string) (domain.MediaIdentity, error) {
	raw, err := s.LookupTMDBDetail(ctx, id, kind, "")
	if err != nil {
		return domain.MediaIdentity{}, err
	}
	return detailIdentity(raw, id, kind)
}

func detailIdentity(raw []byte, id, kind string) (domain.MediaIdentity, error) {
	var d struct {
		ID            int
		Title, Name   string
		OriginalTitle string `json:"original_title"`
		OriginalName  string `json:"original_name"`
		Release       string `json:"release_date"`
		Air           string `json:"first_air_date"`
		Seasons       []struct {
			Number int `json:"season_number"`
			Count  int `json:"episode_count"`
		}
	}
	err := json.Unmarshal(raw, &d)
	w := domain.MediaIdentity{ID: id, Kind: kind, Title: d.Title, Original: d.OriginalTitle}
	date := d.Release
	if kind == "tv" {
		w.Title, w.Original, date = d.Name, d.OriginalName, d.Air
		w.Seasons = map[int]int{}
		for _, s := range d.Seasons {
			w.Seasons[s.Number] = s.Count
		}
	}
	if err != nil || d.ID <= 0 || strconv.Itoa(d.ID) != id || w.Title == "" || (kind != "movie" && kind != "tv") {
		return domain.MediaIdentity{}, domain.Errorf(domain.CodeValidation, "TMDB 详情与选定的类型或 ID 不一致")
	}
	if len(date) >= 4 {
		w.Year, _ = strconv.Atoi(date[:4])
	}
	return w, nil
}

type ingestEntry struct {
	item     domain.FileItem
	parent   string
	evidence domain.IngestFileEvidence
}
type ingestLister interface {
	List(context.Context, int64, string, bool) ([]domain.FileItem, error)
}

func collectIngest(ctx context.Context, fs ingestLister, account int64, root string, extensions map[string]struct{}) ([]ingestEntry, error) {
	seen := map[string]bool{}
	var out []ingestEntry
	var visit func(string, string, *int, int) error
	visit = func(parent, path string, inherited *int, depth int) error {
		if depth > 24 || len(seen) > 4096 || seen[parent] {
			return fmt.Errorf("本次转存的目录结构过大或重复")
		}
		seen[parent] = true
		items, err := fs.List(ctx, account, parent, true)
		if err != nil {
			return err
		}
		for _, f := range items {
			if f.ID == "" {
				return fmt.Errorf("转存条目缺少文件 ID")
			}
			rel := path + f.Name
			if f.IsDir {
				sn := rules.ParseSeasonDirNumber(f.Name)
				if sn == nil {
					sn = inherited
				}
				if err := visit(f.ID, rel+"/", sn, depth+1); err != nil {
					return err
				}
				continue
			}
			if _, ok := extensions[rules.FileExtension(f.Name)]; !ok {
				continue
			}
			if len(out) >= 512 || len(rel) > 2048 {
				return fmt.Errorf("本次媒体文件数量或路径长度超过上限")
			}
			parsed := rules.ParseFilenameStrict(f.Name)
			sn := inherited
			if rules.HasExplicitSeasonToken(f.Name) && parsed.Season != nil {
				if sn != nil && *sn != *parsed.Season {
					return fmt.Errorf("季目录与文件名冲突：%s", rel)
				}
				sn = parsed.Season
			}
			out = append(out, ingestEntry{f, parent, domain.IngestFileEvidence{Index: len(out) + 1, Path: rel, Season: sn, Episode: parsed.Episode}})
		}
		return nil
	}
	err := visit(root, "", nil, 0)
	return out, err
}

// Numeric evidence must be a whole number in the actual path, not a substring of e.g. 1080p.
func supportedNumber(path, token string, n int) bool {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 32 {
		return false
	}
	got, err := strconv.Atoi(token)
	if err != nil {
		v := rules.ChineseNumberToInt(token)
		if v == nil {
			return false
		}
		got = *v
	}
	if got != n {
		return false
	}
	numeric := func(r rune) bool {
		return r >= '0' && r <= '9' || strings.ContainsRune("零〇一二两三四五六七八九十百千", r)
	}
	return slices.Contains(strings.FieldsFunc(path, func(r rune) bool { return !numeric(r) }), token)
}

func boundEpisode(w domain.MediaIdentity, e domain.IngestFileEvidence, v domain.IngestFileVerdict) (*int, *int, error) {
	if !v.Match || strings.TrimSpace(v.Evidence) == "" || !strings.Contains(e.Path, v.Evidence) {
		return nil, nil, fmt.Errorf("无法核实文件属于《%s》：%s", w.Title, e.Path)
	}
	if id := rules.FindTMDBIDInName(e.Path); id != "" && id != w.ID {
		return nil, nil, fmt.Errorf("源文件 TMDB ID 冲突：%s", e.Path)
	}
	if w.Kind == "movie" {
		if e.Episode != nil {
			return nil, nil, fmt.Errorf("电影文件出现剧集编号：%s", e.Path)
		}
		return nil, nil, nil
	}
	season, ep := v.Season, v.Episode
	if e.Season != nil {
		if season != nil && *e.Season != *season {
			return nil, nil, fmt.Errorf("季号冲突：%s", e.Path)
		}
		season = e.Season
	}
	if e.Episode != nil {
		if ep != nil && *ep != *e.Episode {
			return nil, nil, fmt.Errorf("集号冲突：%s", e.Path)
		}
		ep = e.Episode
	}
	if e.Episode == nil && (ep == nil || !supportedNumber(e.Path, v.EpisodeEvidence, *ep)) {
		return nil, nil, fmt.Errorf("集号缺少文件名依据：%s", e.Path)
	}
	if e.Season == nil && (season == nil || !supportedNumber(e.Path, v.SeasonEvidence, *season)) {
		unique := 0
		for n := range w.Seasons {
			if n > 0 {
				if unique != 0 {
					unique = -1
					break
				}
				unique = n
			}
		}
		if unique <= 0 || (season != nil && *season != unique) {
			return nil, nil, fmt.Errorf("季号缺少依据：%s", e.Path)
		}
		season = &unique
	}
	if season == nil || ep == nil || *ep <= 0 || *season < 0 || w.Seasons[*season] < *ep {
		return nil, nil, fmt.Errorf("季集不明或超出 TMDB 集数：%s", e.Path)
	}
	return season, ep, nil
}

// OrganizeIngest builds a transient file-only plan. No whole-directory promotion, cleanup,
// sidecar discovery or overwrite is allowed outside the uniquely created staging folder.
func (s *Service) OrganizeIngest(ctx context.Context, taskID string, account int64, stage, target string, w domain.MediaIdentity, resource string, review domain.IngestFileReviewer) ([]domain.OrganizedMedia, error) {
	if stage == "" || target == "" || stage == target || w.ID == "" || review == nil {
		return nil, fmt.Errorf("缺少已确认的作品或本次转存目录")
	}
	if !s.beginRun(taskID, account) {
		return nil, fmt.Errorf("整理任务正在运行")
	}
	defer s.finishRun(taskID)
	s.discardStop(taskID)
	defer s.discardStop(taskID)
	ctx = s.withAPIDelay(ctx)
	settings := SettingsDict(s.settings)
	ext := stringFromAny(settings["file_extensions"])
	if ext == "" {
		ext = rules.DefaultMediaExtensions
	}
	entries, err := collectIngest(ctx, s.files, account, stage, rules.ParseExtensionSet(ext))
	if err != nil {
		return nil, err
	}
	plan, media, err := buildIngestPlan(ctx, taskID, target, w, resource, review, entries, settings)
	if err != nil {
		return nil, err
	}
	settings["overwrite_existing"] = false
	if err := s.executor.Apply(ctx, plan, taskID, account, nil, settings, ExecutorHooks{CheckStop: func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.checkStop(taskID)
	}}); err != nil {
		return nil, err
	}
	ids := make([]domain.OrganizedMedia, 0, len(entries))
	for _, a := range plan.Actions {
		if a.Status != "done" || a.ResolvedID == "" {
			return nil, fmt.Errorf("整理未完成：%s %s", a.TargetName, a.Error)
		}
		if a.Kind == ActionKindRelocate {
			m := media[a.ID]
			m.ID = a.ResolvedID
			ids = append(ids, m)
		}
	}
	return ids, nil
}

func buildIngestPlan(ctx context.Context, taskID, target string, w domain.MediaIdentity, resource string, review domain.IngestFileReviewer, entries []ingestEntry, settings map[string]any) (*Plan, map[string]domain.OrganizedMedia, error) {
	if w.Kind == "movie" && len(entries) > 1 {
		return nil, nil, fmt.Errorf("单部电影对应多个媒体文件，可能包含花絮、分段或其他作品，请人工核对")
	}
	if len(entries) == 0 {
		return nil, nil, fmt.Errorf("本次转存目录没有可整理媒体")
	}
	plan := &Plan{TaskID: taskID}
	parsed := rules.ParsedMedia{Title: w.Title}
	if w.Year > 0 {
		parsed.Year = &w.Year
	}
	folder := rules.SanitizeFilename(rules.BuildFolderName(parsed, w.ID))
	plan.Actions = append(plan.Actions, PlanAction{ID: "work", Kind: moplan.ActionKindEnsureDir, TargetParentID: target, TargetName: folder})
	seasons := map[int]bool{}
	media := map[string]domain.OrganizedMedia{}
	names := map[string]bool{}
	episodes := map[[2]int]bool{}
	tagOrder := slices.Clone(rules.DefaultMediaTagOrder)
	if raw := stringFromAny(settings["media_tag_order"]); raw != "" {
		_ = json.Unmarshal([]byte(raw), &tagOrder)
	}
	for i := 0; i < len(entries); i += 12 {
		end := min(len(entries), i+12)
		batch := make([]domain.IngestFileEvidence, 0, end-i)
		for _, f := range entries[i:end] {
			batch = append(batch, f.evidence)
		}
		vs, err := review.VerifyIngestFiles(ctx, w, resource, batch)
		if err != nil {
			return nil, nil, err
		}
		if len(vs) != len(batch) {
			return nil, nil, fmt.Errorf("AI 未逐项核对全部源文件")
		}
		byIndex := map[int]domain.IngestFileVerdict{}
		for _, v := range vs {
			byIndex[v.Index] = v
		}
		for _, f := range entries[i:end] {
			v := byIndex[f.evidence.Index]
			sn, ep, err := boundEpisode(w, f.evidence, v)
			if err != nil {
				return nil, nil, err
			}
			parsed.Season, parsed.Episode = sn, ep
			parent := "work"
			if sn != nil {
				pair := [2]int{*sn, *ep}
				if episodes[pair] {
					return nil, nil, fmt.Errorf("多个文件对应 S%02dE%02d，需要人工核对", *sn, *ep)
				}
				episodes[pair] = true
				parent = fmt.Sprintf("season-%d", *sn)
				if !seasons[*sn] {
					plan.Actions = append(plan.Actions, PlanAction{ID: parent, Kind: moplan.ActionKindEnsureDir, TargetParentID: "ref:work", DependsOn: []string{"work"}, TargetName: rules.BuildSeasonFolderName(sn, "Season {season:02d}")})
					seasons[*sn] = true
				}
			}
			base := rules.BuildTargetFilename(parsed, "tmdb", w.ID)
			if tags := rules.BuildMediaInfoTags(rules.ParseFilenameStrict(f.item.Name), tagOrder); tags != "" {
				base += " " + tags
			}
			name := rules.SanitizeFilename(base) + "." + rules.FileExtension(f.item.Name)
			if len(name) > rules.MaxFilenameBytes || len(folder) > rules.MaxFilenameBytes {
				return nil, nil, fmt.Errorf("目标名称过长：%s", name)
			}
			key := strings.ToLower(name)
			if names[key] {
				return nil, nil, fmt.Errorf("多个文件会改为同一名称：%s", name)
			}
			names[key] = true
			dirs := []string{folder}
			if sn != nil {
				dirs = append(dirs, rules.BuildSeasonFolderName(sn, "Season {season:02d}"))
			}
			media[fmt.Sprint("media-", f.evidence.Index)] = domain.OrganizedMedia{Name: name, Size: f.item.Size, Dirs: dirs}
			plan.Actions = append(plan.Actions, PlanAction{ID: fmt.Sprint("media-", f.evidence.Index), Kind: ActionKindRelocate, SourceID: f.item.ID, SourceName: f.item.Name, SourceParentID: f.parent, TargetParentID: "ref:" + parent, DependsOn: []string{parent}, TargetName: name})
		}
	}
	return plan, media, nil
}
