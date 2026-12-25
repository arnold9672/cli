// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"testing"
	"time"

	clie2e "code.byted.org/lark_search/larksuite-cli/tests/cli_e2e"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestMemoryGraphProtocolDryRun(t *testing.T) {
	setMemoryDryRunEnv(t)
	commands := map[string][]string{
		"+graph-range":   {"--start-time-sec", "100", "--end-time-sec", "86501"},
		"+graph-one-hop": {"--root", "2:docA", "--hop", "1"},
		"+graph-search":  {"--query", "最近项目"},
	}
	for command, flags := range commands {
		t.Run(command, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			args := append([]string{"memory", command, "--dry-run"}, flags...)
			result, err := clie2e.RunCmd(ctx, clie2e.Request{Args: args})
			require.NoError(t, err)
			result.AssertExitCode(t, 0)
			plans := gjson.Get(result.Stdout, "api").Array()
			if command == "+graph-range" {
				require.Len(t, plans, 2)
			}
			for _, call := range plans {
				require.False(t, call.Get("body.options").Exists())
				require.False(t, call.Get("body.params.detail_format").Exists())
				require.False(t, call.Get("body.params.detailFormat").Exists())
			}
			require.False(t, gjson.Get(result.Stdout, "graph_query.options").Exists())
			require.False(t, gjson.Get(result.Stdout, "detail_format").Exists())
		})
		for _, flag := range []string{"--detail-format=json", "--use-v2", "--graph-query-use-v2"} {
			t.Run(command+"/"+flag, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				args := append([]string{"memory", command, "--dry-run", flag}, flags...)
				result, err := clie2e.RunCmd(ctx, clie2e.Request{Args: args})
				require.NoError(t, err)
				result.AssertExitCode(t, 2)
				require.Equal(t, "unknown flag", gjson.Get(result.Stderr, "error.params.0.reason").String())
				require.False(t, gjson.Get(result.Stdout, "api").Exists())
			})
		}
	}
}

func TestGraphRangeTargetDryRun(t *testing.T) {
	for _, target := range []struct{ flag, value string }{{"--user", "colleague@example.com"}, {"--user_name", "张三"}} {
		t.Run(target.flag, func(t *testing.T) {
			setMemoryDryRunEnv(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			result, err := clie2e.RunCmd(ctx, clie2e.Request{Args: []string{"memory", "+graph-range", "--dry-run", target.flag, target.value, "--start-time-sec", "100", "--end-time-sec", "86501"}, DefaultAs: "user", Format: "json"})
			require.NoError(t, err)
			result.AssertExitCode(t, 0)
			calls := gjson.Get(result.Stdout, "api").Array()
			require.Len(t, calls, 3)
			require.Equal(t, "https://open.feishu-pre.cn/open-apis/contact/v3/users/search", calls[0].Get("url").String())
			require.Equal(t, target.value, calls[0].Get("body.query").String())
			require.True(t, calls[0].Get("body.filter.exclude_outer_contact").Bool())
			for _, c := range calls[1:] {
				require.Equal(t, "https://open.feishu-pre.cn/open-apis/search/v2/memory_hub/graph_query", c.Get("url").String())
				require.Equal(t, "<resolved_open_id>", c.Get("body.user_id").String())
			}
			require.Equal(t, "ppe_trajectory_real_time", gjson.Get(result.Stdout, "headers.X-TT-Env").String())
		})
	}
}
