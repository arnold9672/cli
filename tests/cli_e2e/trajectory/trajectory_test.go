// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package trajectory

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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
