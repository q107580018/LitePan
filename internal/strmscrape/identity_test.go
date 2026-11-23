package strmscrape

import (
	"context"
	"fmt"
	"litepan/internal/domain"
	"litepan/internal/settings"
	"litepan/internal/store"
	"litepan/internal/strm"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateAndScrapePinnedMovie(t *testing.T) {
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
	cfg, err := settings.New(ctx, st.Configs)
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/3/movie/42" {
			t.Errorf("unexpected lookup: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"id":42,"title":"影片","release_date":"2020-01-01"}`)
	}))
	defer api.Close()
	root := t.TempDir()
	drive, err := st.Accounts.Create(ctx, &domain.Account{Name: "drive", DriverType: "localfs", IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	tid, err := st.StrmTasks.Create(ctx, &domain.StrmTask{Name: "库", AccountID: drive, Path: "/media", OutputFolder: "A", GroupDir: "电影", Recursive: true, Extensions: "mkv", ScanMode: domain.StrmScanModeFullSync})
	if err != nil {
		t.Fatal(err)
	}
	ss := strm.NewService(strm.ServiceOptions{Repo: st.StrmTasks, Settings: cfg, StrmDir: root})
	svc := New(Options{Strm: ss, Settings: cfg, StrmDir: root, DataDir: t.TempDir()})
	if err = svc.UpdateSettings(ctx, Settings{TmdbAPIKey: "fake", TmdbAPIHost: api.URL}); err != nil {
		t.Fatal(err)
	}
	title := "影片 (2020) {tmdb-42}"
	media := []domain.OrganizedMedia{{ID: "a", Name: title + ".mkv", Dirs: []string{title}, Size: 4 << 30}}
	sibling := filepath.Join(root, "电影", "A", "other", "wrong.nfo")
	mustMkdir(t, filepath.Dir(sibling))
	mustWrite(t, sibling, "unchanged")
	generated, err := ss.GenerateIngest(ctx, tid, drive, "/media", media)
	if err != nil {
		t.Fatal(err)
	}
	w := domain.MediaIdentity{ID: "42", Kind: "movie", Title: "影片", Year: 2020}
	if err = svc.ScrapeIdentity(ctx, tid, drive, generated, w); err != nil {
		t.Fatal(err)
	}
	nfo := filepath.Join(root, "电影", "A", title, title+".nfo")
	b, err := os.ReadFile(nfo)
	if err != nil || !strings.Contains(string(b), "<tmdbid>42</tmdbid>") {
		t.Fatalf("%s: %v", b, err)
	}
	wrong := "<movie><title>同名作品</title><tmdbid>43</tmdbid></movie>"
	mustWrite(t, nfo, wrong)
	if err = svc.ScrapeIdentity(ctx, tid, drive, generated, w); err == nil {
		t.Fatal("accepted conflicting NFO")
	}
	b, _ = os.ReadFile(nfo)
	if string(b) != wrong {
		t.Fatal("conflicting NFO overwritten")
	}
	b, _ = os.ReadFile(sibling)
	if string(b) != "unchanged" {
		t.Fatal("unrelated work touched")
	}
	media[0].ID = "other"
	if _, err = ss.GenerateIngest(ctx, tid, drive, "/media", media); err == nil {
		t.Fatal("overwrote another file reference")
	}
}

func TestNFOIdentityRequiresConsistentTypedIDs(t *testing.T) {
	for _, c := range []struct {
		xml string
		ok  bool
	}{{`<movie><uniqueid type="tmdb">42</uniqueid></movie>`, true}, {`<movie><tmdbid>42</tmdbid><uniqueid type="tmdb">43</uniqueid></movie>`, false}, {`<tvshow><tmdbid>42</tmdbid></tvshow>`, false}, {`<movie><title>同名作品</title></movie>`, false}} {
		if nfoIdentity([]byte(c.xml), "movie", "42") != c.ok {
			t.Fatal(c.xml)
		}
	}
}
