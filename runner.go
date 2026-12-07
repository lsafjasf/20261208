package experimentledger

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Runner interface {
	Run(suite string, exp Experiment, env Environment) RunRecord
}

type MockRunner struct {
	Now func() time.Time
}

func (r MockRunner) Run(suite string, exp Experiment, env Environment) RunRecord {
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	env.Normalize()
	started := now().UTC()
	rec := RunRecord{
		SchemaVersion: SchemaVersion,
		Suite:         suite,
		ExperimentID:  exp.ID,
		Seed:          exp.Seed,
		Parameters:    cloneFloatMap(exp.Parameters),
		Environment:   env,
		Status:        StatusSuccess,
		Metrics:       cloneFloatMap(exp.Mock.Metrics),
		Exceptions:    cloneExceptions(exp.Mock.Exceptions),
		StartedAt:     started,
		FinishedAt:    started,
	}
	if rec.Metrics == nil {
		rec.Metrics = map[string]float64{}
	}
	injectMockMetrics(&rec.Metrics, exp, env)
	rec.Exceptions = canonicalExceptions(rec.Exceptions)
	rec.Artifacts = buildArtifacts(exp, rec)
	rec.FinishedAt = now().UTC()
	rec.RunID = makeRunID(exp, rec)

	if exp.Mock.Fail {
		code := exp.Mock.FailureCode
		if code == "" {
			code = "mock_failure"
		}
		message := exp.Mock.FailureCause
		if message == "" {
			message = "local mock marked this experiment as failed"
		}
		rec.Status = StatusFailed
		rec.Failure = &FailureBasis{
			Code:       code,
			Message:    message,
			Exceptions: cloneExceptions(rec.Exceptions),
			Metrics:    cloneFloatMap(rec.Metrics),
		}
	}
	return rec
}

func injectMockMetrics(metrics *map[string]float64, exp Experiment, env Environment) {
	values := make(map[string]float64, len(exp.Parameters)+len(exp.Mock.Boundaries))
	for k, v := range exp.Parameters {
		values[k] = v
	}
	for k, v := range exp.Mock.Boundaries {
		values[k] = v
	}
	if len(values) == 0 {
		return
	}

	keys := sortedFloatKeys(values)
	var sum float64
	for _, key := range keys {
		sum += values[key]
		(*metrics)["mock.input."+key] = values[key]
	}
	(*metrics)["mock.input.sum"] = sum
	(*metrics)["mock.seed.sample"] = seededSample(exp.Seed, env, values)
	for _, key := range sortedFloatKeys(exp.Mock.Boundaries) {
		(*metrics)["mock.boundary."+key] = exp.Mock.Boundaries[key]
	}
	(*metrics)["mock.boundary.count"] = float64(len(exp.Mock.Boundaries))
}

func seededSample(seed int64, env Environment, values map[string]float64) float64 {
	payload := struct {
		Seed        int64              `json:"seed"`
		Fingerprint string             `json:"fingerprint"`
		Values      map[string]float64 `json:"values"`
	}{
		Seed:        seed,
		Fingerprint: env.Fingerprint,
		Values:      values,
	}
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	n := uint64(sum[0])<<32 | uint64(sum[1])<<16 | uint64(sum[2])<<8 | uint64(sum[3])
	return float64(n%1_000_000) / 1_000_000
}

func buildArtifacts(exp Experiment, rec RunRecord) []Artifact {
	if len(exp.Mock.Artifacts) == 0 {
		content, _ := CanonicalJSON(struct {
			Seed       int64              `json:"seed"`
			Parameters map[string]float64 `json:"parameters"`
			Boundaries map[string]float64 `json:"boundaries"`
			Metrics    map[string]float64 `json:"metrics"`
		}{
			Seed:       rec.Seed,
			Parameters: rec.Parameters,
			Boundaries: exp.Mock.Boundaries,
			Metrics:    rec.Metrics,
		})
		hash, size := artifactHash(string(content))
		return []Artifact{{Name: "mock-result.json", SHA256: hash, SizeBytes: size}}
	}
	out := make([]Artifact, 0, len(exp.Mock.Artifacts))
	for _, spec := range exp.Mock.Artifacts {
		name := strings.TrimSpace(spec.Name)
		if name == "" {
			name = "artifact"
		}
		hash, size := artifactHash(spec.Content)
		out = append(out, Artifact{Name: name, SHA256: hash, SizeBytes: size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func makeRunID(exp Experiment, rec RunRecord) string {
	nonce := make([]byte, 4)
	if _, err := rand.Read(nonce); err != nil {
		for i := range nonce {
			nonce[i] = byte(rec.StartedAt.UnixNano() >> (8 * i))
		}
	}
	suffix := hex.EncodeToString(nonce)
	return fmt.Sprintf("%s-%s-%s", exp.ID, rec.StartedAt.Format("20060102T150405.000000000Z"), suffix)
}

func cloneFloatMap(in map[string]float64) map[string]float64 {
	if in == nil {
		return nil
	}
	out := make(map[string]float64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneExceptions(in []Exception) []Exception {
	if in == nil {
		return nil
	}
	out := make([]Exception, len(in))
	for i, exception := range in {
		out[i] = exception
		if exception.Details != nil {
			out[i].Details = make(map[string]string, len(exception.Details))
			for k, v := range exception.Details {
				out[i].Details[k] = v
			}
		}
	}
	return out
}

func canonicalExceptions(in []Exception) []Exception {
	out := cloneExceptions(in)
	sort.Slice(out, func(i, j int) bool {
		return exceptionKey(out[i]) < exceptionKey(out[j])
	})
	return out
}

func exceptionKey(e Exception) string {
	if len(e.Details) == 0 {
		return e.Code + "\x00" + e.Message
	}
	b, _ := CanonicalJSON(e.Details)
	return e.Code + "\x00" + e.Message + "\x00" + string(b)
}

func exceptionsEqual(a, b []Exception) bool {
	aa := canonicalExceptions(a)
	bb := canonicalExceptions(b)
	if len(aa) != len(bb) {
		return false
	}
	for i := range aa {
		if exceptionKey(aa[i]) != exceptionKey(bb[i]) {
			return false
		}
	}
	return true
}

func sortedFloatKeys(m map[string]float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
