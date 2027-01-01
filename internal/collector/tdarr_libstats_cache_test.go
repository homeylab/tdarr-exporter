package collector

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// pieBodyWithFiles builds a get-pies response reporting the given number of files.
func pieBodyWithFiles(t *testing.T, files int) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{"pieStats": map[string]any{"totalFiles": files}})
	if err != nil {
		t.Fatalf("marshal pie body: %v", err)
	}
	return body
}

// libraryFiles returns tdarr_library_files by library_id.
func libraryFiles(mfs []*dto.MetricFamily) map[string]float64 {
	out := map[string]float64{}
	for _, mf := range mfs {
		if mf.GetName() != "tdarr_library_files" {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, lp := range m.GetLabel() {
				if lp.GetName() == "library_id" {
					out[lp.GetValue()] = m.GetGauge().GetValue()
				}
			}
		}
	}
	return out
}

// libStatsFixture is a collector with library_stats_cache_seconds=300 over a fake Tdarr.
type libStatsFixture struct {
	t     *testing.T
	api   *fakeTdarrAPI
	c     *TdarrCollector
	stats string
	pies  string
}

func newLibStatsFixture(t *testing.T, libs ...TdarrLibraryInfo) *libStatsFixture {
	t.Helper()
	cfg := newTestConfig(t)
	cfg.LibraryStatsCacheSeconds = 300
	api := newSuccessFakeAPI(cfg)
	f := &libStatsFixture{t: t, api: api, c: newTdarrCollectorWithAPI(cfg, api), stats: cfg.TdarrStatsPath, pies: cfg.TdarrPieStatsPath}
	f.setLibs(libs...)
	return f
}

func (f *libStatsFixture) setLibs(libs ...TdarrLibraryInfo) {
	f.t.Helper()
	body, err := json.Marshal(libs)
	if err != nil {
		f.t.Fatalf("marshal libraries: %v", err)
	}
	f.api.setResponse(fakeKey{path: f.stats, disc: "LibrarySettingsJSONDB"}, body)
}

func (f *libStatsFixture) setFiles(libID string, files int) {
	f.t.Helper()
	f.api.setResponse(fakeKey{path: f.pies, disc: libID}, pieBodyWithFiles(f.t, files))
}

func (f *libStatsFixture) wantFiles(when, libID string, want float64) []*dto.MetricFamily {
	f.t.Helper()
	mfs := gatherMetricFamilies(f.t, f.c)
	if got, ok := libraryFiles(mfs)[libID]; !ok || got != want {
		f.t.Errorf("%s: tdarr_library_files{library_id=%q} = %v (present %v), want %v", when, libID, got, ok, want)
	}
	return mfs
}

func TestLibraryStatsCache_ReusedUntilExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newLibStatsFixture(t, TdarrLibraryInfo{LibraryId: "lib1", Name: "One"})
		f.setFiles("lib1", 1)
		f.wantFiles("first scrape", "lib1", 1)

		f.setFiles("lib1", 2)
		time.Sleep(299 * time.Second)
		f.wantFiles("just before expiry", "lib1", 1)
		// Reuse must not extend the age: this is 300s after the fetch, 1s after the last scrape.
		time.Sleep(time.Second)
		f.wantFiles("at expiry", "lib1", 2)
	})
}

func TestLibraryStatsCache_LibraryListChangesShowImmediately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newLibStatsFixture(t, TdarrLibraryInfo{LibraryId: "lib1", Name: "One"})
		f.setFiles("lib1", 1)
		f.wantFiles("first scrape", "lib1", 1)

		// Renamed: the new name shows while the numbers are still reused.
		f.setFiles("lib1", 2)
		f.setFiles("lib2", 5)
		f.setLibs(TdarrLibraryInfo{LibraryId: "lib1", Name: "Renamed"}, TdarrLibraryInfo{LibraryId: "lib2", Name: "Two"})
		time.Sleep(time.Minute)
		mfs := f.wantFiles("after rename", "lib1", 1)
		if !libraryInfoHasSeries(mfs, "lib1", "Renamed") || libraryInfoHasSeries(mfs, "lib1", "One") {
			t.Error("after rename: tdarr_library_info must carry only the new name")
		}
		if got := libraryFiles(mfs)["lib2"]; got != 5 {
			t.Errorf("new library: files = %v, want 5", got)
		}

		// Removed: gone at once, and its old numbers don't come back if the id returns.
		f.setLibs(TdarrLibraryInfo{LibraryId: "lib2", Name: "Two"})
		if _, ok := libraryFiles(gatherMetricFamilies(t, f.c))["lib1"]; ok {
			t.Error("removed library is still emitted")
		}
		f.setLibs(TdarrLibraryInfo{LibraryId: "lib1", Name: "One"})
		f.wantFiles("library returned", "lib1", 2)
	})
}

func TestLibraryStatsCache_FailedFetchNotSaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newLibStatsFixture(t, TdarrLibraryInfo{LibraryId: "lib1", Name: "One"}, TdarrLibraryInfo{LibraryId: "lib2", Name: "Two"})
		f.setFiles("lib1", 1)
		f.setFiles("lib2", 1)
		lib2 := fakeKey{path: f.pies, disc: "lib2"}
		f.api.setError(lib2, statErr{"pie fetch failed"})
		mfs := f.wantFiles("lib2 failing", "lib1", 1)
		if up := upValueFromFamilies(mfs); up != 0 {
			t.Errorf("lib2 failing: tdarr_up = %v, want 0", up)
		}

		// The next scrape retries lib2 and keeps reusing lib1.
		delete(f.api.errors, lib2)
		f.setFiles("lib1", 9)
		mfs = f.wantFiles("lib2 recovered", "lib2", 1)
		if got := libraryFiles(mfs)["lib1"]; got != 1 {
			t.Errorf("lib2 recovered: lib1 files = %v, want 1 (reused)", got)
		}
		if up := upValueFromFamilies(mfs); up != 1 {
			t.Errorf("lib2 recovered: tdarr_up = %v, want 1", up)
		}

		// An expired library whose refetch fails is dropped, not served past its age.
		f.api.setError(lib2, statErr{"pie fetch failed"})
		time.Sleep(300 * time.Second)
		mfs = gatherMetricFamilies(t, f.c)
		if _, ok := libraryFiles(mfs)["lib2"]; ok {
			t.Error("expired library was served after its refetch failed")
		}
		if up := upValueFromFamilies(mfs); up != 0 {
			t.Errorf("expired and failing: tdarr_up = %v, want 0", up)
		}
	})
}

// slowPieAPI answers get-pies requests after delay, with the values from when the
// request arrived, like a server that is busy calculating.
type slowPieAPI struct {
	*fakeTdarrAPI
	piePath string
	delay   time.Duration
}

func (a *slowPieAPI) DoPostRequest(ctx context.Context, path string, target any, payload []byte) error {
	err := a.fakeTdarrAPI.DoPostRequest(ctx, path, target, payload)
	if path == a.piePath {
		time.Sleep(a.delay)
	}
	return err
}

func TestLibraryStatsCache_AgeCountsFromRequestStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newLibStatsFixture(t, TdarrLibraryInfo{LibraryId: "lib1", Name: "One"})
		slow := &slowPieAPI{fakeTdarrAPI: f.api, piePath: f.pies, delay: 30 * time.Second}
		f.c.api = slow
		f.setFiles("lib1", 1)
		f.wantFiles("slow first scrape", "lib1", 1)

		slow.delay = 0
		f.setFiles("lib1", 2)
		time.Sleep(270 * time.Second)
		f.wantFiles("300s after the request, 270s after the response", "lib1", 2)
	})
}

func TestLibraryStatsCache_SlowScrapeDoesNotReplaceNewerStats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newLibStatsFixture(t, TdarrLibraryInfo{LibraryId: "lib1", Name: "One"})
		slow := &slowPieAPI{fakeTdarrAPI: f.api, piePath: f.pies, delay: 30 * time.Second}
		f.c.api = slow
		f.setFiles("lib1", 1)

		// Scrape A asks first but is answered last.
		done := make(chan struct{})
		go func() {
			defer close(done)
			ch := make(chan prometheus.Metric, 1000)
			f.c.Collect(ch)
		}()
		synctest.Wait()

		time.Sleep(time.Second)
		slow.delay = 0
		f.setFiles("lib1", 2)
		f.wantFiles("overlapping scrape", "lib1", 2)
		<-done
		f.wantFiles("after the slow scrape finished", "lib1", 2)
	})
}

func TestLibraryStatsCache_LibraryLosingItsNameIsReported(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newLibStatsFixture(t, TdarrLibraryInfo{LibraryId: "lib1", Name: "One"})
		f.setFiles("lib1", 1)
		f.wantFiles("first scrape", "lib1", 1)

		f.setLibs(TdarrLibraryInfo{LibraryId: "lib1"})
		mfs := gatherMetricFamilies(t, f.c)
		if _, ok := libraryFiles(mfs)["lib1"]; ok {
			t.Error("library without a name is emitted")
		}
		if up := upValueFromFamilies(mfs); up != 0 {
			t.Errorf("tdarr_up = %v, want 0", up)
		}
	})
}
