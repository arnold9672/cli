// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package trajectory

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func binary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "trajectory-cli")
	if b, err := exec.Command("go", "build", "-mod=readonly", "-o", bin, "../../../cmd/trajectory-cli").CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v %s", err, b)
	}
	return bin
}

func TestDryRun(t *testing.T) {
	bin := binary(t)
	t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
	t.Setenv("LARKSUITE_CLI_OPEN_BASE_URL", "https://example.invalid")
	for _, mode := range []string{"query", "download"} {
		a := []string{mode, "--dry-run", "--sources", "im", "--start", "1797782400000", "--end", "1797868800000"}
		if mode == "download" {
			a = append(a, "--output", "export", "--user", "ou_test")
		}
		c := exec.Command(bin, a...)
		c.Dir = t.TempDir()
		b, err := c.Output()
		if err != nil {
			t.Fatal(err)
		}
		var v struct {
			Data struct {
				Method, URL string
				Headers     map[string]string
				Body        map[string]any
			}
		}
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		d := v.Data
		if d.Method != "POST" || d.URL != "https://open.feishu-pre.cn/open-apis/search/v2/memory_hub/trajectory_query" || d.Headers["X-TT-Env"] != "ppe_trajectory_real_time" || d.Headers["X-Use-PPE"] != "1" || d.Headers["Authorization"] != "" || d.Body["mode"] != mode || d.Body["pack_content"] != false {
			t.Fatal("unexpected dry-run request")
		}
		if (mode == "download") != (d.Body["target_user_id"] == "ou_test") {
			t.Fatal("wrong target")
		}
	}
}

func TestDryRunTarget(t *testing.T) {
	bin := binary(t)
	for _, target := range []struct{ flag, value string }{{"--user", "colleague@example.com"}, {"--user_name", "张三"}} {
		t.Run(target.flag, func(t *testing.T) {
			t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
			c := exec.Command(bin, "download", "--dry-run", target.flag, target.value, "--sources", "im", "--start", "1797782400000", "--end", "1797868800000", "--output", "export")
			c.Dir = t.TempDir()
			b, err := c.Output()
			if err != nil {
				t.Fatal(err)
			}
			var v struct {
				Data struct {
					Lookup struct{ URL, Scope string } `json:"target_lookup"`
					Body   struct {
						Target string `json:"target_user_id"`
					}
				}
			}
			if json.Unmarshal(b, &v) != nil || bytes.Contains(b, []byte(target.value)) || v.Data.Lookup.URL != "https://open.feishu-pre.cn/open-apis/contact/v3/users/search" || v.Data.Lookup.Scope != "contact:user:search" || v.Data.Body.Target != "<resolved_open_id>" {
				t.Fatal("unexpected target lookup preview")
			}
		})
	}
}

func TestDryRunWindows(t *testing.T) {
	bin := binary(t)
	t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
	for _, mode := range []string{"query", "download"} {
		for _, tc := range []struct {
			end   string
			count int
		}{
			{"1798387200000", 0}, // single window keeps the original dry-run shape
			{"1798387200001", 2},
			{"1800547200000", 5},
		} {
			args := []string{mode, "--dry-run", "--sources", "im", "--start", "1797782400000", "--end", tc.end}
			if mode == "download" {
				args = append(args, "--output", "export")
			}
			c := exec.Command(bin, args...)
			c.Dir = t.TempDir()
			b, err := c.Output()
			if err != nil {
				t.Fatal(err)
			}
			var v struct {
				Data struct {
					Count int `json:"window_count"`
					Body  struct {
						Start int64 `json:"start_time_ms"`
						End   int64 `json:"end_time_ms"`
					}
				}
			}
			if json.Unmarshal(b, &v) != nil || v.Data.Count != tc.count || v.Data.Body.Start != 1797782400000 || v.Data.Body.End != 1798387200000 {
				t.Fatal(string(b))
			}
		}
	}
}

// Opt-in: only the current user, explicit test window, no personal data in test logs.
func TestLiveSelf(t *testing.T) {
	mode := os.Getenv("TRAJECTORY_LIVE_MODE")
	if mode != "query" && mode != "download" {
		t.Skip("set TRAJECTORY_LIVE_MODE and a test window")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	args := []string{mode, "--sources", "im", "--start", os.Getenv("TRAJECTORY_START"), "--end", os.Getenv("TRAJECTORY_END")}
	if mode == "download" {
		args = append(args, "--output", "self")
		if name := os.Getenv("TRAJECTORY_SELF_NAME"); name != "" {
			args = append(args, "--user_name", name)
		} else if email := os.Getenv("TRAJECTORY_SELF_EMAIL"); email != "" {
			args = append(args, "--user", email)
		}
	}
	c := exec.CommandContext(ctx, binary(t), args...)
	c.Dir = t.TempDir()
	b, err := c.Output()
	if err != nil {
		t.Fatalf("PPE %s: %v", mode, err)
	}
	var envelope struct {
		OK   bool
		Data struct {
			Items    []json.RawMessage
			Finished bool `json:"pagination_finished"`
		}
	}
	if err := json.Unmarshal(b, &envelope); err != nil || !envelope.OK || mode == "download" && !envelope.Data.Finished || mode == "query" && envelope.Data.Items == nil {
		t.Fatal("invalid CLI result")
	}
}

// Opt in with an eight-day window containing fewer than 100 meeting leaves.
// Compare the CLI's combined page with independent calls on either side.
func TestLiveQueryWindows(t *testing.T) {
	if os.Getenv("TRAJECTORY_LIVE_MODE") != "windows" {
		t.Skip("set TRAJECTORY_LIVE_MODE=windows and TRAJECTORY_START (RFC3339)")
	}
	start, err := time.Parse(time.RFC3339, os.Getenv("TRAJECTORY_START"))
	if err != nil {
		t.Fatal(err)
	}
	mid := start.Add(7 * 24 * time.Hour)
	end := mid.Add(24 * time.Hour)
	bin := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	fetch := func(a, b time.Time, size int, token string) ([]string, string) {
		args := []string{"query", "--start", a.Format(time.RFC3339), "--end", b.Format(time.RFC3339), "--sources", "vc", "--actions", "PARTICIPANT_LEAVE", "--page-size", strconv.Itoa(size)}
		if token != "" {
			args = append(args, "--page-token", token)
		}
		raw, err := exec.CommandContext(ctx, bin, args...).Output()
		if err != nil {
			t.Fatal(err)
		}
		var resp struct {
			Data struct {
				Items []struct {
					ID string `json:"trajectory_id"`
				}
				Token string `json:"page_token"`
			}
		}
		if json.Unmarshal(raw, &resp) != nil || resp.Data.Items == nil {
			t.Fatal("invalid query result")
		}
		var ids []string
		for _, item := range resp.Data.Items {
			ids = append(ids, item.ID)
		}
		return ids, resp.Data.Token
	}
	left, lt := fetch(start, mid, 100, "")
	right, rt := fetch(mid, end, 100, "")
	if lt != "" || rt != "" || len(left)+len(right) > 100 || len(left) == 0 || len(right) == 0 {
		t.Skip("choose a sample with results in both windows and at most 100 events")
	}
	combined, token := fetch(start, end, 100, "")
	if token != "" || !slices.Equal(combined, append(left, right...)) {
		t.Fatal("combined result differs from separate windows")
	}
	first, token := fetch(start, end, len(left), "")
	if token == "" || !slices.Equal(first, left) {
		t.Fatal("missing boundary cursor or unexpected first page")
	}
	next, _ := fetch(start, end, len(left), token)
	if len(next) == 0 || len(next) > len(right) || !slices.Equal(next, right[:len(next)]) {
		t.Fatal("incorrect continuation across window boundary")
	}
}
