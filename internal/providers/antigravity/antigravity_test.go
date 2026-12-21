package antigravity

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hoanglong2311/AI-limit/internal/provider"
)

const sampleJSON = `{
  "status": "SUCCESS",
  "command": {
    "name": "usage",
    "data": {
      "groups": [
        {
          "name": "Gemini Models",
          "buckets": [
            {"id": "gemini-weekly", "window": "weekly", "remaining_fraction": 0.88, "reset_time": "2026-12-28T03:28:01Z"},
            {"id": "gemini-5h", "window": "5h", "remaining_fraction": 0.815, "reset_time": "2026-12-21T19:57:20Z"}
          ]
        },
        {
          "name": "Claude and GPT models",
          "buckets": [
            {"id": "3p-weekly", "window": "weekly", "remaining_fraction": 0.39, "reset_time": "2026-12-26T07:01:52Z"},
            {"id": "3p-5h", "window": "5h", "remaining_fraction": 1}
          ]
        }
      ]
    }
  }
}`

func TestFetchAllRowsAndCache(t *testing.T) {
	var calls atomic.Int32
	now := time.Date(2026, 12, 21, 16, 0, 0, 0, time.UTC)
	c := &Client{
		Now: func() time.Time { return now },
		Run: func(context.Context) ([]byte, error) {
			calls.Add(1)
			return []byte(sampleJSON), nil
		},
	}
	rows := Rows(c)
	if len(rows) != 4 {
		t.Fatalf("got %d rows", len(rows))
	}
	wantPct := []float64{18.5, 12.0, 0.0, 61.0}
	wantReset := []bool{true, true, false, true}
	for i, p := range rows {
		u, err := p.Fetch(context.Background())
		if err != nil {
			t.Fatalf("%s: %v", p.ID(), err)
		}
		if u.Kind != provider.KindQuota || math.Abs(u.UsedPercent-wantPct[i]) > 1e-6 {
			t.Errorf("%s: got %.4f want %.4f", p.ID(), u.UsedPercent, wantPct[i])
		}
		if !u.ResetAt.IsZero() != wantReset[i] {
			t.Errorf("%s: reset=%v wantHasReset=%v", p.ID(), u.ResetAt, wantReset[i])
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 CLI call across 4 rows, got %d", calls.Load())
	}
	if !c.NextAllowed().Equal(now.Add(MinInterval)) {
		t.Fatalf("NextAllowed=%v", c.NextAllowed())
	}
}

func TestResetPassedReturnsErrReset(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	c := &Client{
		Now: func() time.Time { return now },
		Run: func(context.Context) ([]byte, error) { return []byte(sampleJSON), nil },
	}
	p := &Provider{Client: c, BucketID: BucketGemini5h, Title: "Antigravity · Gemini 5h"}
	_, err := p.Fetch(context.Background())
	if !errors.Is(err, provider.ErrReset) {
		t.Fatalf("got %v, want ErrReset", err)
	}
}

func TestMissingBucketReturnsStale(t *testing.T) {
	now := time.Date(2026, 12, 21, 16, 0, 0, 0, time.UTC)
	c := &Client{
		Now: func() time.Time { return now },
		Run: func(context.Context) ([]byte, error) {
			return []byte(`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","buckets":[{"id":"gemini-weekly","remaining_fraction":0.5}]}]}}}`), nil
		},
	}
	p := &Provider{Client: c, BucketID: Bucket3PWeekly, Title: "Antigravity · Claude/GPT tuần"}
	_, err := p.Fetch(context.Background())
	if !errors.Is(err, provider.ErrStale) {
		t.Fatalf("got %v, want ErrStale", err)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []string{
		`{`,
		`{"status":"ERROR"}`,
		`{"status":"SUCCESS","command":{}}`,
		`{"status":"SUCCESS","command":{"data":{"groups":[{"buckets":[{"id":"gemini-5h","remaining_fraction":1.5}]}]}}}`,
	}
	now := time.Date(2026, 12, 21, 16, 0, 0, 0, time.UTC)
	for _, raw := range cases {
		c := &Client{
			Now: func() time.Time { return now },
			Run: func(context.Context) ([]byte, error) { return []byte(raw), nil },
		}
		p := &Provider{Client: c, BucketID: BucketGemini5h}
		if _, err := p.Fetch(context.Background()); err == nil {
			t.Errorf("expected error for %s", raw)
		}
	}
}
