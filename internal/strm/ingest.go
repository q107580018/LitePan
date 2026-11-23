package strm

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"litepan/internal/domain"
)

// GenerateIngest is additive. Do not call directory reconciliation on an incomplete listing:
// full-sync cleanup or metadata synchronization would affect unrelated entries.
func (s *Service) GenerateIngest(ctx context.Context, id, account int64, library string, media []domain.OrganizedMedia) ([]domain.GeneratedMedia, error) {
	t, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	scope := strings.TrimRight(t.Path, "/")
	if t.AccountID != account || len(media) == 0 || (library != scope && !strings.HasPrefix(library, scope+"/")) {
		return nil, fmt.Errorf("整理目标不属于已确认的 STRM 任务")
	}
	release, ok := s.TryBeginTaskFileOperation(id)
	if !ok {
		return nil, fmt.Errorf("STRM 任务忙")
	}
	defer release()
	cfg := s.scanSettings()
	rules := newScanRules(t, cfg)
	token, err := s.ensureToken(ctx)
	if err != nil {
		return nil, err
	}
	baseDirs := SafeDirSegments(strings.TrimPrefix(library, scope))
	outDir := TaskOutputDir(s.strmDir, TaskRelDir(t.GroupDir, t.OutputFolder))
	if err = os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(outDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	out := []domain.GeneratedMedia{}
	for _, f := range media {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		dirs := append(append([]string{}, baseDirs...), f.Dirs...)
		if !rules.classify(f.ID, f.Name, f.Size, dirs).hasMedia || matchesKeywordRules(f.Name, rules.excludeFiles) {
			return nil, fmt.Errorf("文件不符合 STRM 范围：%s", f.Name)
		}
		for _, dir := range dirs {
			if matchesKeywordRules(dir, rules.excludeDirs) {
				return nil, fmt.Errorf("目录被 STRM 任务排除：%s", dir)
			}
		}
		rel := LocalRelPath("", dirs, f.Name, cfg.ISOFilenameEnabled)
		if err := root.MkdirAll(filepath.Dir(rel), 0755); err != nil {
			return nil, err
		}
		want := BuildPlayURL(s.scanBaseURL(), account, f.ID, f.Name, token, s.SignatureEnabled(), s.secret)
		file, err := root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if os.IsExist(err) {
			st, e := root.Lstat(rel)
			if e != nil || !st.Mode().IsRegular() || st.Size() > 16384 {
				return nil, fmt.Errorf("已有 STRM 不是可验证的普通文件：%s", rel)
			}
			existing, e := root.Open(rel)
			if e != nil {
				return nil, e
			}
			raw, e := io.ReadAll(io.LimitReader(existing, 16384))
			_ = existing.Close()
			ref, ok := ParsePlayReference(string(raw))
			if e != nil || !ok || ref.AccountID != account || ref.FileID != f.ID {
				return nil, fmt.Errorf("已有 STRM 引用不同文件：%s", rel)
			}
		} else if err != nil {
			return nil, err
		} else {
			_, e := io.WriteString(file, want)
			ce := file.Close()
			if e != nil {
				return nil, e
			}
			if ce != nil {
				return nil, ce
			}
		}
		out = append(out, domain.GeneratedMedia{ID: f.ID, RelPath: rel})
	}
	return out, nil
}
