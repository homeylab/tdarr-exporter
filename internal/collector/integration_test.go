package collector

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/rs/zerolog"
)

const (
	envTestTdarrURL    = "TEST_TDARR_URL"
	envTestTdarrAPIKey = "TEST_TDARR_API_KEY"
)

// TestIntegration scrapes the real Tdarr at TEST_TDARR_URL. Run it with `task test:integration`,
// which also adds the sample library (scripts/local/tdarr-seed.sh) and starts the encode
// (scripts/local/tdarr-encode.sh) that it checks for.
//
// A field that Tdarr renames or drops decodes to 0 without an error, so these checks use values
// that are never 0 on a working Tdarr. tdarr_up alone would miss it.
func TestIntegration(t *testing.T) {
	tdarrURL := os.Getenv(envTestTdarrURL)
	if tdarrURL == "" {
		t.Skipf("set %s to run this test, or use `task test:integration`", envTestTdarrURL)
	}
	// The debug logs include every response, which would bury a failure under thousands of lines.
	level := zerolog.GlobalLevel()
	zerolog.SetGlobalLevel(zerolog.WarnLevel)
	t.Cleanup(func() { zerolog.SetGlobalLevel(level) })

	// One collector for the whole test, like a running exporter: library stats have to catch up
	// without a restart (#143).
	registry := newIntegrationRegistry(t, tdarrURL, os.Getenv(envTestTdarrAPIKey))

	// The order matters. The worker only exists while the clip encodes, so it is checked first.
	t.Run("running worker", func(t *testing.T) {
		waitFor(t, registry, 60*time.Second, func(s *scrape) {
			cpuTranscode := labels{"node_name": "local", "worker_type": "transcode", "compute_type": "cpu"}
			s.wantValue(1, "tdarr_node_worker_count", cpuTranscode)
			s.wantValue(1, "tdarr_node_worker_limit", cpuTranscode)
			s.wantValue(1, "tdarr_node_worker_info", labels{
				"node_name":    "local",
				"worker_type":  "transcode",
				"compute_type": "cpu",
				"flow_worker":  "false",
				"worker_file":  "/media/encode/clip.mp4",
			})
			s.wantValue(1, "tdarr_node_worker_status", labels{"worker_status": "Processing"})
			s.wantPositive("tdarr_node_worker_ratio", nil)
			s.wantPositive("tdarr_node_worker_fps", nil)
			s.wantPositive("tdarr_node_worker_eta_seconds", nil)
			s.wantPositive("tdarr_node_worker_original_file_size_bytes", nil)
			s.wantRecent("tdarr_node_worker_job_start_timestamp_seconds")
			s.wantRecent("tdarr_node_worker_step_start_timestamp_seconds")
			s.wantRecent("tdarr_node_worker_status_timestamp_seconds")
		})
	})

	t.Run("server, node and sample library", func(t *testing.T) {
		// Tdarr reports 0 for a node's resources until a few seconds after it connects.
		waitFor(t, registry, 30*time.Second, func(s *scrape) {
			s.wantValue(1, "tdarr_up", nil)
			s.wantValue(1, "tdarr_server_healthy", nil)
			s.wantPositive("tdarr_server_uptime_seconds", nil)
			s.wantLabelSet("tdarr_server_info", "version")

			local := labels{"node_name": "local"}
			s.wantValue(1, "tdarr_node_info", local)
			s.wantPositive("tdarr_node_uptime_seconds", local)
			s.wantPositive("tdarr_node_heap_used_bytes", local)
			s.wantPositive("tdarr_node_heap_total_bytes", local)
			s.wantPositive("tdarr_node_host_mem_used_bytes", local)
			s.wantPositive("tdarr_node_host_mem_total_bytes", local)

			s.wantPositive("tdarr_files", nil)
			sample := s.libraryID("Sample")
			s.wantValue(3, "tdarr_library_files", labels{"library_id": sample})
			s.wantValue(3, "tdarr_library_transcodes", labels{"library_id": sample, "status": "queued"})
			s.wantValue(3, "tdarr_library_health_checks", labels{"library_id": sample, "status": "queued"})
			s.wantValue(2, "tdarr_library_video_codecs", labels{"library_id": sample, "codec": "h264"})
			s.wantValue(1, "tdarr_library_video_codecs", labels{"library_id": sample, "codec": "hevc"})
			s.wantValue(2, "tdarr_library_video_containers", labels{"library_id": sample, "container_type": "mkv"})
			s.wantValue(1, "tdarr_library_video_containers", labels{"library_id": sample, "container_type": "mp4"})
			s.wantValue(3, "tdarr_library_video_resolutions", labels{"library_id": sample, "resolution": "480p"})
		})
	})

	t.Run("wrong API key", func(t *testing.T) {
		s := gather(t, newIntegrationRegistry(t, tdarrURL, "tapi_wrong"))
		s.wantValue(0, "tdarr_up", nil)
		// The server metrics stay: Tdarr answers /api/v2/status without a key.
		for name := range s.families {
			if strings.HasPrefix(name, "tdarr_library_") || strings.HasPrefix(name, "tdarr_node_") {
				s.problemf("%s is reported, want no library or node metrics", name)
			}
		}
		for _, p := range s.problems {
			t.Error(p)
		}
	})

	t.Run("finished encode", func(t *testing.T) {
		waitFor(t, registry, 90*time.Second, func(s *scrape) {
			s.wantValue(1, "tdarr_up", nil)
			s.wantValue(0, "tdarr_node_worker_count", labels{"worker_type": "transcode", "compute_type": "cpu"})
		})
		// Library stats can be about a minute behind: see docs/metrics-internals.md.
		waitFor(t, registry, 2*time.Minute, func(s *scrape) {
			s.wantPositive("tdarr_transcodes_completed", nil)
			s.wantNonZero("tdarr_size_diff_bytes", nil)
			encode := labels{"library_id": s.libraryID("Encode")}
			s.wantValue(1, "tdarr_library_transcodes_completed_total", encode)
			s.wantNonZero("tdarr_library_size_diff_bytes", encode)
			s.wantValue(1, "tdarr_library_transcodes", labels{"library_id": encode["library_id"], "status": "success"})
		})
	})
}

func newIntegrationRegistry(t *testing.T, tdarrURL, apiKey string) *prometheus.Registry {
	t.Helper()
	parsed, err := url.Parse(tdarrURL)
	if err != nil {
		t.Fatalf("parse %s: %v", envTestTdarrURL, err)
	}
	cfg := newGoldenTestConfig(t)
	cfg.UrlParsed = parsed
	cfg.ApiKey = apiKey
	registry := prometheus.NewRegistry()
	registry.MustRegister(NewTdarrCollector(t.Context(), cfg))
	return registry
}

// waitFor scrapes once a second until check finds no problems. If that takes longer than timeout, it
// fails with the scrape that had the fewest: after the encode, every worker metric is missing.
func waitFor(t *testing.T, registry *prometheus.Registry, timeout time.Duration, check func(*scrape)) {
	t.Helper()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	deadline := time.Now().Add(timeout)
	var fewest []string
	for {
		s := gather(t, registry)
		check(s)
		if len(s.problems) == 0 {
			return
		}
		if fewest == nil || len(s.problems) < len(fewest) {
			fewest = s.problems
		}
		if time.Now().After(deadline) {
			t.Fatalf("still wrong after %s:\n%s", timeout, strings.Join(fewest, "\n"))
		}
		<-ticker.C
	}
}

type labels map[string]string

// scrape holds the result of one scrape and what is wrong with it.
type scrape struct {
	families map[string]*dto.MetricFamily
	problems []string
}

func gather(t *testing.T, registry *prometheus.Registry) *scrape {
	t.Helper()
	gathered, err := registry.Gather()
	if err != nil {
		t.Fatalf("gather metrics: %v", err)
	}
	families := make(map[string]*dto.MetricFamily, len(gathered))
	for _, family := range gathered {
		families[family.GetName()] = family
	}
	return &scrape{families: families}
}

func (s *scrape) problemf(format string, args ...any) {
	s.problems = append(s.problems, fmt.Sprintf(format, args...))
}

// find returns the only series of a metric that has the given labels. Other labels are ignored.
func (s *scrape) find(name string, want labels) (*dto.Metric, bool) {
	var found []*dto.Metric
	for _, metric := range s.families[name].GetMetric() {
		if hasLabels(metric, want) {
			found = append(found, metric)
		}
	}
	if len(found) != 1 {
		s.problemf("%s %v: found %d series, want 1", name, want, len(found))
		return nil, false
	}
	return found[0], true
}

func hasLabels(metric *dto.Metric, want labels) bool {
	matched := 0
	for _, label := range metric.GetLabel() {
		if value, ok := want[label.GetName()]; ok && value == label.GetValue() {
			matched++
		}
	}
	return matched == len(want)
}

// value works for gauges and counters, the only types this exporter has.
func value(metric *dto.Metric) float64 {
	if metric.GetCounter() != nil {
		return metric.GetCounter().GetValue()
	}
	return metric.GetGauge().GetValue()
}

func (s *scrape) wantValue(want float64, name string, l labels) {
	if metric, ok := s.find(name, l); ok && value(metric) != want {
		s.problemf("%s %v = %v, want %v", name, l, value(metric), want)
	}
}

func (s *scrape) wantPositive(name string, l labels) {
	if metric, ok := s.find(name, l); ok && !(value(metric) > 0) {
		s.problemf("%s %v = %v, want more than 0", name, l, value(metric))
	}
}

func (s *scrape) wantNonZero(name string, l labels) {
	if metric, ok := s.find(name, l); ok && value(metric) == 0 {
		s.problemf("%s %v = 0, want another value", name, l)
	}
}

// wantRecent checks for a Unix timestamp in seconds from the last few minutes. A wrong unit is off by
// decades or more.
func (s *scrape) wantRecent(name string) {
	metric, ok := s.find(name, nil)
	if !ok {
		return
	}
	now := float64(time.Now().Unix())
	if got := value(metric); got < now-600 || got > now+60 {
		s.problemf("%s = %.0f, want a time in seconds close to %.0f", name, got, now)
	}
}

func (s *scrape) wantLabelSet(name, label string) {
	metric, ok := s.find(name, nil)
	if !ok {
		return
	}
	for _, l := range metric.GetLabel() {
		if l.GetName() == label && l.GetValue() != "" {
			return
		}
	}
	s.problemf("%s has no %s", name, label)
}

// libraryID looks up a library by name, because Tdarr gives it a random id.
func (s *scrape) libraryID(name string) string {
	metric, ok := s.find("tdarr_library_info", labels{"library_name": name})
	if !ok {
		return ""
	}
	for _, label := range metric.GetLabel() {
		if label.GetName() == "library_id" {
			return label.GetValue()
		}
	}
	return ""
}
