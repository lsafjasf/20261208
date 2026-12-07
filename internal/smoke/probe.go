package smoke

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxBodyBytes    = 64 << 10
	bodySampleRunes = 240
)

type Prober struct {
	client *http.Client
}

func NewProber() *Prober {
	return &Prober{
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (p *Prober) Probe(ctx context.Context, spec ProbeSpec) StepResult {
	result := StepResult{Name: spec.Name, Method: spec.Method, URL: spec.URL}
	timeout := time.Duration(spec.TimeoutMS) * time.Millisecond
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, spec.Method, spec.URL, nil)
	if err != nil {
		return transportFailure(result, 0, 0, err)
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "smokecheck/"+SchemaVersion)

	started := time.Now()
	resp, err := p.client.Do(req)
	latency := time.Since(started)
	result.LatencyMS = latency.Milliseconds()
	if err != nil {
		return classifyTransportError(result, err)
	}
	defer resp.Body.Close()

	body, truncated, readErr := readLimited(resp.Body)
	result.StatusCode = resp.StatusCode
	result.BodyTruncated = truncated
	result.BodyDigest = digest(body)
	result.BodySample = sample(body)
	if readErr != nil {
		return classifyTransportError(result, fmt.Errorf("read response body: %w", readErr))
	}

	classifyResponse(&result, spec, resp.StatusCode, body)
	return result
}

func classifyTransportError(result StepResult, err error) StepResult {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		result.Outcome = OutcomeTimeout
		result.Timeout = true
		result.Error = "probe timed out: " + err.Error()
		return result
	}
	result.Outcome = OutcomeTransportError
	result.Error = err.Error()
	return result
}

func classifyResponse(result *StepResult, spec ProbeSpec, status int, body []byte) {
	if status != spec.ExpectStatus {
		result.Outcome = OutcomeBusinessFailure
		result.BusinessFailure = true
		result.Error = fmt.Sprintf("expected status %d, got %d", spec.ExpectStatus, status)
		return
	}

	bodyText := string(body)
	for _, marker := range spec.FailOnBodyContains {
		if marker != "" && strings.Contains(bodyText, marker) {
			result.Outcome = OutcomeBusinessFailure
			result.BusinessFailure = true
			result.Error = fmt.Sprintf("response matched failure marker %q", marker)
			return
		}
	}
	if spec.ExpectBodyContains != "" && !strings.Contains(bodyText, spec.ExpectBodyContains) {
		result.Outcome = OutcomeBusinessFailure
		result.BusinessFailure = true
		result.Error = fmt.Sprintf("response body did not contain %q", spec.ExpectBodyContains)
		return
	}
	if spec.MaxLatencyMS > 0 && result.LatencyMS > spec.MaxLatencyMS {
		result.Outcome = OutcomeLatencyBudgetExceeded
		result.Error = fmt.Sprintf("latency %dms exceeded budget %dms", result.LatencyMS, spec.MaxLatencyMS)
		return
	}
	result.Outcome = OutcomeSuccess
}

func readLimited(reader io.Reader) ([]byte, bool, error) {
	body, err := io.ReadAll(io.LimitReader(reader, maxBodyBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(body) > maxBodyBytes {
		return body[:maxBodyBytes], true, nil
	}
	return body, false, nil
}

func digest(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func sample(body []byte) string {
	text := strings.TrimSpace(string(body))
	if !utf8.ValidString(text) {
		text = fmt.Sprintf("%q", body)
	}
	if utf8.RuneCountInString(text) <= bodySampleRunes {
		return text
	}
	runes := []rune(text)
	return string(runes[:bodySampleRunes]) + "..."
}

func transportFailure(result StepResult, status int, latency int64, err error) StepResult {
	result.StatusCode = status
	result.LatencyMS = latency
	result.Outcome = OutcomeTransportError
	result.Error = err.Error()
	return result
}
