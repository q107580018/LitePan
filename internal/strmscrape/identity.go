package strmscrape

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"litepan/internal/domain"
	"litepan/internal/mediaorganize/rules"
	"litepan/internal/mediaorganize/tmdb"
	"litepan/internal/strm"
)

func readCheckedFile(path string, limit int64) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, fmt.Errorf("无效或过大的文件：%s", filepath.Base(path))
	}
	return os.ReadFile(path)
}

// Kodi-style uniqueid and the legacy tmdbid must agree if both exist.
func nfoIdentity(b []byte, root, id string) bool {
	var n struct {
		XMLName xml.Name
		Legacy  []string `xml:"tmdbid"`
		IDs     []struct {
			Type  string `xml:"type,attr"`
			Value string `xml:",chardata"`
		} `xml:"uniqueid"`
	}
	if xml.Unmarshal(b, &n) != nil || n.XMLName.Local != root {
		return false
	}
	all := n.Legacy
	for _, uid := range n.IDs {
		if strings.EqualFold(uid.Type, "tmdb") {
			all = append(all, uid.Value)
		}
	}
	if len(all) == 0 {
		return false
	}
	for _, value := range all {
		if strings.TrimSpace(value) != id {
			return false
		}
	}
	return true
}

// No fuzzy match, alternate media namespace or automatic overwrite on this path.
func checkIdentityNFO(g workGroup, w domain.MediaIdentity, required bool) error {
	paths := workNFOCandidates(g, w.Kind)
	if w.Kind == "movie" {
		siblings, err := os.ReadDir(g.absDir)
		if err != nil {
			return err
		}
		for _, d := range siblings {
			if strings.EqualFold(filepath.Ext(d.Name()), ".nfo") {
				paths = append(paths, filepath.Join(g.absDir, d.Name()))
			}
		}
	}
	other := "tvshow.nfo"
	root := "movie"
	if w.Kind == "tv" {
		root = "tvshow"
		other = "movie.nfo"
	}
	if _, err := os.Lstat(filepath.Join(g.absDir, other)); !os.IsNotExist(err) {
		return fmt.Errorf("作品目录含有冲突类型的 %s", other)
	}
	found := false
	for _, p := range paths {
		b, err := readCheckedFile(p, 4<<20)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !nfoIdentity(b, root, w.ID) {
			return fmt.Errorf("%s 的 NFO 类型或 TMDB ID 与 %s/%s 不一致，未覆盖", filepath.Base(p), w.Kind, w.ID)
		}
		found = true
	}
	if required && !found {
		return fmt.Errorf("未读到已确认作品的 NFO")
	}
	return nil
}

func checkEpisodeNFO(path string, sn, en, id int, required bool) error {
	b, err := readCheckedFile(path, 4<<20)
	if os.IsNotExist(err) && !required {
		return nil
	}
	if err != nil {
		return err
	}
	var n episodeNFO
	if xml.Unmarshal(b, &n) != nil || n.Season != strconv.Itoa(sn) || n.Episode != strconv.Itoa(en) || !nfoIdentity(b, "episodedetails", strconv.Itoa(id)) {
		return fmt.Errorf("分集 NFO 与 TMDB 季集身份冲突：%s", filepath.Base(path))
	}
	return nil
}

func episodeExpectations(ctx context.Context, c *tmdb.Client, g workGroup, w domain.MediaIdentity) (map[string][3]int, error) {
	cache := map[int]*tmdbSeasonDetail{}
	out := map[string][3]int{}
	for _, entry := range g.entries {
		sn, en := parseStrmSeasonEpisode(entry.absPath)
		if sn == nil || en == nil {
			return nil, fmt.Errorf("生成的 STRM 缺少季集编号")
		}
		detail := cache[*sn]
		if detail == nil {
			var err error
			detail, err = fetchSeasonDetail(ctx, c, w.ID, *sn)
			if err != nil {
				return nil, err
			}
			if detail == nil {
				return nil, fmt.Errorf("TMDB 缺少季详情")
			}
			cache[*sn] = detail
		}
		id := 0
		for _, ep := range detail.Episodes {
			if ep.EpisodeNumber == *en {
				id = ep.ID
				break
			}
		}
		if id <= 0 {
			return nil, fmt.Errorf("TMDB 中没有 S%02dE%02d", *sn, *en)
		}
		out[strings.TrimSuffix(entry.absPath, filepath.Ext(entry.absPath))+".nfo"] = [3]int{*sn, *en, id}
	}
	return out, nil
}

func (s *Service) ScrapeIdentity(ctx context.Context, taskID, account int64, media []domain.GeneratedMedia, w domain.MediaIdentity) error {
	if len(media) == 0 || w.ID == "" || (w.Kind != "movie" && w.Kind != "tv") {
		return fmt.Errorf("缺少本次 STRM 或已确认的作品")
	}
	if !s.operationMu.TryLock() {
		return fmt.Errorf("刮削任务正在运行")
	}
	defer s.operationMu.Unlock()
	release, ok := s.strm.TryBeginTaskFileOperation(taskID)
	if !ok {
		return fmt.Errorf("STRM 任务目录忙")
	}
	defer release()
	task, root, err := s.resolveTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task.AccountID != account {
		return fmt.Errorf("STRM 账号已变更")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	entries := make([]strmEntry, 0, len(media))
	for _, m := range media {
		if !filepath.IsLocal(m.RelPath) {
			return fmt.Errorf("无效 STRM 路径")
		}
		p := filepath.Join(root, m.RelPath)
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil || !isInside(root, resolved) || resolved != p {
			return fmt.Errorf("本次 STRM 路径无效")
		}
		b, err := readCheckedFile(p, 16384)
		if err != nil {
			return err
		}
		ref, ok := strm.ParsePlayReference(string(b))
		if !ok || ref.AccountID != account || ref.FileID != m.ID {
			return fmt.Errorf("STRM 引用与本次整理文件不符")
		}
		entries = append(entries, strmEntry{absPath: p, relPath: m.RelPath})
	}
	groups := groupWorks(root, entries)
	if len(groups) != 1 || len(filterWorksByScope(groups, s.GetScope(taskID).ExcludedDirs)) != 1 {
		return fmt.Errorf("作品目录不唯一或被排除")
	}
	g := groups[0]
	g.pinned = true
	if g.flatFile != "" || rules.FindTMDBIDInName(filepath.Base(g.absDir)) != w.ID || inferMediaType(g) != w.Kind {
		return fmt.Errorf("本地作品目录的 ID 或类型不符")
	}
	// Only regular files and directories inside this work are valid write targets.
	if err := filepath.WalkDir(g.absDir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("作品目录含有非普通文件，已停止刮削")
		}
		return ctx.Err()
	}); err != nil {
		return err
	}
	if err := checkIdentityNFO(g, w, false); err != nil {
		return err
	}
	client := s.newTMDBClient()
	if client == nil {
		return fmt.Errorf("未配置刮削 TMDB API Key")
	}
	raw, err := client.Lookup(ctx, w.ID, w.Kind)
	if err != nil {
		return err
	}
	info, err := decodeTMDBInfo(raw, w.Kind)
	if err != nil {
		return err
	}
	if info.TMDBID != w.ID || (w.Year > 0 && (info.Year == nil || *info.Year != w.Year)) || (info.Title != w.Title && (w.Original == "" || w.Original != info.Original)) {
		return fmt.Errorf("刮削详情返回了不同的 TMDB ID")
	}
	extras := w.Kind == "tv" && s.GetSettings().EpisodeInfo
	var episodes map[string][3]int
	if w.Kind == "tv" {
		episodes, err = episodeExpectations(ctx, client, g, w)
		if err != nil {
			return err
		}
		for p, e := range episodes {
			if err := checkEpisodeNFO(p, e[0], e[1], e[2], false); err != nil {
				return err
			}
		}
	}
	if _, err = s.writeMatchedOpts(ctx, client, g, info, false, extras); err != nil {
		return err
	}
	if err = checkIdentityNFO(g, w, true); err != nil {
		return err
	}
	if extras {
		for p, e := range episodes {
			if err := checkEpisodeNFO(p, e[0], e[1], e[2], true); err != nil {
				return err
			}
		}
	}
	return s.RebuildIndex(ctx, taskID)
}
