package smoke

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
)

func newMockServer(t *testing.T, version string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(MockHandler(version))
	t.Cleanup(server.Close)
	return server
}

func mockProbe(serverURL, name, path string) ProbeSpec {
	return ProbeSpec{
		Name:      name,
		Method:    "GET",
		URL:       serverURL + path,
		TimeoutMS: 500,
	}
}

func healthProbes(serverURL string) []ProbeSpec {
	health := mockProbe(serverURL, "health", "/healthz")
	health.ExpectBodyContains = `"status":"ok"`
	orders := mockProbe(serverURL, "orders", "/api/orders")
	orders.ExpectBodyContains = `"code":0`
	return []ProbeSpec{health, orders}
}

func anomalyProbes(serverURL string) []ProbeSpec {
	slow := mockProbe(serverURL, "slow", "/api/slow")
	slow.TimeoutMS = 60
	business := mockProbe(serverURL, "business", "/api/business-error")
	business.FailOnBodyContains = []string{`"code":40901`}
	serverError := mockProbe(serverURL, "server-error", "/api/error-500")
	return []ProbeSpec{slow, business, serverError}
}

func testConfig(t *testing.T, serverURL, version string, probes []ProbeSpec) Config {
	t.Helper()
	cfg := Config{
		Service:   "demo-api",
		Version:   version,
		ReleaseID: "release-" + version,
		Probes:    probes,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate config: %v", err)
	}
	return cfg
}

func runAt(t *testing.T, cfg Config, outDir string, seed bool, runID string) Result {
	t.Helper()
	result, err := RunCheck(t.Context(), cfg, RunOptions{
		OutDir: outDir,
		Seed:   seed,
		RunID:  runID,
	})
	if err != nil {
		t.Fatalf("run check: %v", err)
	}
	return result
}

func loadJSON[T any](t *testing.T, path string) T {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return value
}
