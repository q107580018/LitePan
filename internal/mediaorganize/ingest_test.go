package mediaorganize

import (
	"context"
	"litepan/internal/domain"
	"testing"
)

type ingestTree map[string][]domain.FileItem

func (tree ingestTree) List(_ context.Context, _ int64, id string, _ bool) ([]domain.FileItem, error) {
	return tree[id], nil
}
func TestIngestScopeAndEpisodeEvidence(t *testing.T) {
	tree := ingestTree{"shared": {{ID: "other", Name: "other.mkv"}}, "stage": {{ID: "s", Name: "Season 02", IsDir: true}}, "s": {{ID: "in", Name: "奇怪名字.章三.mkv"}, {ID: "sub", Name: "extra.srt"}}}
	files, err := collectIngest(context.Background(), tree, 1, "stage", map[string]struct{}{"mkv": {}})
	if err != nil || len(files) != 1 || files[0].item.ID != "in" {
		t.Fatalf("%v %v", files, err)
	}
	e := files[0].evidence
	e.Episode = nil
	n := 3
	v := domain.IngestFileVerdict{Index: 1, Match: true, Evidence: "奇怪名字", EpisodeEvidence: "三", Episode: &n}
	w := domain.MediaIdentity{ID: "24", Kind: "tv", Seasons: map[int]int{2: 12}}
	sn, ep, err := boundEpisode(w, e, v)
	if err != nil || *sn != 2 || *ep != 3 {
		t.Fatal(sn, ep, err)
	}
	n = 4
	if _, _, err := boundEpisode(w, e, v); err == nil {
		t.Fatal("unsupported episode accepted")
	}
	n = 3
	w.Seasons[2] = 2
	if _, _, err := boundEpisode(w, e, v); err == nil {
		t.Fatal("episode out of range accepted")
	}
	w.Seasons[2] = 12
	e.Path = "wrong {tmdb-25}/" + e.Path
	if _, _, err := boundEpisode(w, e, v); err == nil {
		t.Fatal("conflicting ID accepted")
	}
}
func TestIdentityRequiresTypedDetail(t *testing.T) {
	raw := []byte(`{"id":42,"name":"剧版","first_air_date":"2023-01-01","seasons":[{"season_number":1,"episode_count":30}]}`)
	w, err := detailIdentity(raw, "42", "tv")
	if err != nil || w.Year != 2023 || w.Seasons[1] != 30 {
		t.Fatal(w, err)
	}
	for _, invalid := range [][2]string{{"42", "movie"}, {"43", "tv"}} {
		if _, err = detailIdentity(raw, invalid[0], invalid[1]); err == nil {
			t.Fatal(invalid)
		}
	}
}

type verdictFn func([]domain.IngestFileEvidence) []domain.IngestFileVerdict

func (f verdictFn) VerifyIngestFiles(_ context.Context, _ domain.MediaIdentity, _ string, items []domain.IngestFileEvidence) ([]domain.IngestFileVerdict, error) {
	return f(items), nil
}
func TestPinnedPlanNeverSchedulesDirectoryMovesOrUnverifiedFiles(t *testing.T) {
	ep := 3
	w := domain.MediaIdentity{ID: "42", Kind: "tv", Title: "剧版", Year: 2023, Seasons: map[int]int{1: 12}}
	entries := []ingestEntry{{item: domain.FileItem{ID: "f", Name: "WEIRD.Chapter.03.mkv"}, parent: "private", evidence: domain.IngestFileEvidence{Index: 1, Path: "剧版/WEIRD.Chapter.03.mkv"}}}
	f := verdictFn(func(_ []domain.IngestFileEvidence) []domain.IngestFileVerdict {
		return []domain.IngestFileVerdict{{Index: 1, Match: true, Evidence: "剧版", EpisodeEvidence: "03", Episode: &ep}}
	})
	p, m, err := buildIngestPlan(context.Background(), "task", "TV-root", w, "剧版", f, entries, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Actions) != 3 || p.Actions[0].TargetParentID != "TV-root" || p.Actions[2].SourceParentID != "private" || p.Actions[2].SourceID != "f" || m["media-1"].Name != "剧版 (2023) {tmdb-42} S01E03.mkv" {
		t.Fatal(p, m)
	}
	entries = append(entries, entries[0])
	p, _, err = buildIngestPlan(context.Background(), "task", "TV-root", w, "剧版", f, entries, nil)
	if err == nil || p != nil {
		t.Fatal("partial verdict authorized a write plan")
	}
}
