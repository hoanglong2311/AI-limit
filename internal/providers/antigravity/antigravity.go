// Package antigravity reports Google Antigravity quota usage by invoking the
// unmodified official `agy usage --json` CLI subcommand on demand.
//
// It never reads Antigravity OAuth tokens directly and never calls internal
// backend endpoints. The caller is expected to trigger refreshes only when
// the user opens the popover or clicks Refresh, subject to MinInterval.
package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/hoanglong2311/AI-limit/internal/provider"
)

const (
	MinInterval = 5 * time.Minute
	Timeout     = 20 * time.Second

	SetupHint = "Chưa cài hoặc chưa đăng nhập Antigravity CLI (chạy `agy login`)"
	UsageHint = "xem bằng lệnh `agy usage`"
)

const (
	BucketGemini5h     = "gemini-5h"
	BucketGeminiWeekly = "gemini-weekly"
	Bucket3P5h         = "3p-5h"
	Bucket3PWeekly     = "3p-weekly"
)

type cliOutput struct {
	Status  string `json:"status"`
	Command *struct {
		Name string `json:"name"`
		Data *struct {
			Groups []struct {
				Name    string   `json:"name"`
				Buckets []bucket `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

type bucket struct {
	ID                string   `json:"id"`
	Window            string   `json:"window"`
	RemainingFraction *float64 `json:"remaining_fraction"`
	ResetTime         string   `json:"reset_time"`
}

// Client invokes `agy usage --json` at most once per MinInterval and shares
// the parsed buckets across all Antigravity rows.
type Client struct {
	// Run overrides invoking the `agy` binary (used in tests).
	Run func(ctx context.Context) ([]byte, error)
	// Binary overrides the path to `agy`. When empty, findBinary is used.
	Binary      string
	Now         func() time.Time
	MinInterval time.Duration

	mu      sync.Mutex
	last    time.Time
	lastRes map[string]bucket
	lastErr error
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Client) minInterval() time.Duration {
	if c.MinInterval > 0 {
		return c.MinInterval
	}
	return MinInterval
}

// NextAllowed is the earliest time a new CLI call may be made; zero if none yet.
func (c *Client) NextAllowed() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last.IsZero() {
		return time.Time{}
	}
	return c.last.Add(c.minInterval())
}

func findBinary() (string, error) {
	if p, err := exec.LookPath("agy"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".local", "bin", "agy"),
		"/opt/homebrew/bin/agy",
		"/usr/local/bin/agy",
		filepath.Join(home, ".gemini", "bin", "agy"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", exec.ErrNotFound
}

func (c *Client) runCLI(ctx context.Context) ([]byte, error) {
	if c.Run != nil {
		return c.Run(ctx)
	}
	bin := c.Binary
	if bin == "" {
		var err error
		bin, err = findBinary()
		if err != nil {
			return nil, provider.NoKey(SetupHint)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "usage", "--json")
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, provider.NoKey(SetupHint)
		}
		return nil, errors.New("Antigravity: không chạy được `agy usage`")
	}
	return out, nil
}

func (c *Client) get(ctx context.Context) (map[string]bucket, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.last.IsZero() && c.now().Sub(c.last) < c.minInterval() {
		return c.lastRes, c.lastErr
	}
	raw, err := c.runCLI(ctx)
	var buckets map[string]bucket
	if err == nil {
		buckets, err = parse(raw)
	}
	if ctx.Err() == nil {
		c.last, c.lastRes, c.lastErr = c.now(), buckets, err
	}
	return buckets, err
}

func parse(raw []byte) (map[string]bucket, error) {
	var out cliOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("Antigravity: JSON không hợp lệ")
	}
	if out.Status != "SUCCESS" {
		return nil, errors.New("Antigravity: trạng thái phản hồi không thành công")
	}
	if out.Command == nil || out.Command.Data == nil {
		return nil, errors.New("Antigravity: phản hồi thiếu dữ liệu usage")
	}
	res := make(map[string]bucket)
	for _, g := range out.Command.Data.Groups {
		for _, b := range g.Buckets {
			if b.ID != "" {
				res[b.ID] = b
			}
		}
	}
	if len(res) == 0 {
		return nil, provider.Stale("Antigravity: không có dữ liệu hạn mức")
	}
	return res, nil
}

// Provider is one quota window row for an Antigravity model group.
type Provider struct {
	Client   *Client
	BucketID string
	Title    string
}

// Rows returns the four Antigravity rows split into two service blocks:
// "Antigravity · Gemini" (5h, tuần) and "Antigravity · Claude/GPT" (5h, tuần).
func Rows(c *Client) []provider.Provider {
	return []provider.Provider{
		&Provider{Client: c, BucketID: BucketGemini5h, Title: "Antigravity · Gemini 5h"},
		&Provider{Client: c, BucketID: BucketGeminiWeekly, Title: "Antigravity · Gemini tuần"},
		&Provider{Client: c, BucketID: Bucket3P5h, Title: "Antigravity · Claude/GPT 5h"},
		&Provider{Client: c, BucketID: Bucket3PWeekly, Title: "Antigravity · Claude/GPT tuần"},
	}
}

func (p *Provider) ID() string      { return "antigravity:" + p.BucketID }
func (p *Provider) Service() string { return p.Title }
func (p *Provider) Account() string { return "" }

func (p *Provider) Fetch(ctx context.Context) (provider.Usage, error) {
	buckets, err := p.Client.get(ctx)
	if err != nil {
		return provider.Usage{}, err
	}
	b, ok := buckets[p.BucketID]
	if !ok || b.RemainingFraction == nil {
		return provider.Usage{}, provider.Stale("Antigravity: không có hạn mức " + p.BucketID)
	}
	rem := *b.RemainingFraction
	if rem < 0 || rem > 1 {
		return provider.Usage{}, fmt.Errorf("Antigravity: remaining_fraction ngoài 0..1 (%g)", rem)
	}
	used := (1 - rem) * 100
	if used < 0 {
		used = 0
	} else if used > 100 {
		used = 100
	}
	u := provider.Usage{Kind: provider.KindQuota, UsedPercent: used}
	if b.ResetTime != "" {
		t, err := time.Parse(time.RFC3339Nano, b.ResetTime)
		if err != nil {
			return provider.Usage{}, errors.New("Antigravity: reset_time không hợp lệ")
		}
		u.ResetAt = t
		if !p.Client.now().Before(t) {
			return provider.Usage{}, provider.Reset("Antigravity: cửa sổ đã reset, chờ số liệu mới")
		}
	}
	return u, nil
}
