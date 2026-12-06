// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/internal/core"
	"code.byted.org/lark_search/larksuite-cli/internal/credential"
	"code.byted.org/lark_search/larksuite-cli/internal/httpmock"
	"code.byted.org/lark_search/larksuite-cli/shortcuts/common"
)

func TestLiveGraphCommandWindows(t *testing.T) {
	for _, cmd := range []common.Shortcut{liveGraphScan, liveGraphDetail, liveGraphNeighbors} {
		for _, tc := range []struct {
			flags []string
			valid bool
		}{
			{[]string{"--today"}, true},
			{[]string{"--start-ms", "1796054400000", "--end-ms", "1796140800000"}, true},
			{[]string{"--start-ms", "1796054400000"}, false},
			{[]string{"--today", "--end-ms", "1796140800000"}, false},
		} {
			f, stdout, _, _ := cmdutil.TestFactory(t, memoryTestConfig(t))
			args := []string{cmd.Command, "--dry-run", "--as", "user"}
			if cmd.Command != liveGraphScan.Command {
				args = append(args, "--id", "node")
			}
			args = append(args, tc.flags...)
			err := runMemoryShortcut(t, cmd, args, f, stdout)
			if (err == nil) != tc.valid {
				t.Fatalf("%s %v: %v", cmd.Command, tc.flags, err)
			}
		}
	}
}

func TestLiveGraphDeclaredScopesCoverAllOpenAPISources(t *testing.T) {
	want := append([]string{memoryScope}, liveGraphAllDownstreamScopes...)
	for _, cmd := range []common.Shortcut{liveGraphScan, liveGraphDetail, liveGraphNeighbors} {
		got := cmd.DeclaredScopesForIdentity("user")
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s DeclaredScopesForIdentity(user) = %v, want %v", cmd.Command, got, want)
		}
	}
}

func TestLiveGraphSourceSpecificScopeResolution(t *testing.T) {
	if got := collectScopesForSources([]string{"im", "doc", "meeting"}); len(got) != 0 {
		t.Fatalf("internal RPC sources should require no extra scopes, got %v", got)
	}
	if got := collectScopesForSources([]string{"calendar"}); !reflect.DeepEqual(got, []string{"calendar:calendar:read", "calendar:calendar.event:read"}) {
		t.Fatalf("calendar scopes = %v", got)
	}
	if got := collectScopesForSources([]string{"base", "sheets"}); !reflect.DeepEqual(got, []string{
		"search:docs:read", "wiki:node:read", "base:table:read", "base:field:read", "base:record:read", "base:history:read", "sheets:spreadsheet:read",
	}) {
		t.Fatalf("base+sheets scopes = %v", got)
	}
	if got := collectScopesForNodeIDs([]string{"calendar:ev1", "im:day1"}); !reflect.DeepEqual(got, []string{"calendar:calendar:read", "calendar:calendar.event:read"}) {
		t.Fatalf("detail node ID scopes = %v", got)
	}
	if got := collectScopesForNodeIDs([]string{"unknown_id"}); len(got) != 0 {
		t.Fatalf("unknown node prefix should return empty, got %v", got)
	}
}

type staticLiveGraphTokenResolver struct {
	scopes string
}

func (r *staticLiveGraphTokenResolver) ResolveToken(_ context.Context, _ credential.TokenSpec) (*credential.TokenResult, error) {
	return &credential.TokenResult{Token: "u-test-token", Scopes: r.scopes}, nil
}

func TestLiveGraphPreflightRejectsMissingDownstreamScopes(t *testing.T) {
	cfg := memoryTestConfig(t)
	f, stdout, _, _ := cmdutil.TestFactory(t, cfg)
	f.Credential = credential.NewCredentialProvider(
		nil,
		&staticAccountResolver{cfg: cfg},
		&staticLiveGraphTokenResolver{scopes: "memory:hub calendar:calendar:read"},
		nil,
	)

	err := runMemoryShortcut(t, liveGraphScan, []string{
		"+live-scan", "--as", "user", "--today", "--sources", "calendar",
	}, f, stdout)
	if err == nil {
		t.Fatal("expected missing scope error for calendar:calendar.event:read")
	}
	var permErr *errs.PermissionError
	if !errors.As(err, &permErr) {
		t.Fatalf("expected *errs.PermissionError, got %T: %v", err, err)
	}
	if !reflect.DeepEqual(permErr.MissingScopes, []string{"calendar:calendar.event:read"}) {
		t.Fatalf("MissingScopes = %v, want [calendar:calendar.event:read]", permErr.MissingScopes)
	}
}

type staticAccountResolver struct {
	cfg *core.CliConfig
}

func (r *staticAccountResolver) ResolveAccount(_ context.Context) (*credential.Account, error) {
	return credential.AccountFromCliConfig(r.cfg), nil
}

func TestLiveGraphOptionsJSONAndMaxPagesValidation(t *testing.T) {
	f, stdout, _, _ := cmdutil.TestFactory(t, memoryTestConfig(t))
	if err := runMemoryShortcut(t, liveGraphScan, []string{
		"+live-scan", "--dry-run", "--as", "user", "--today", "--options-json", `{"calendar":"{}"}`, "--max-pages", "5",
	}, f, stdout); err != nil {
		t.Fatalf("valid scan options-json failed: %v", err)
	}

	f2, stdout2, _, _ := cmdutil.TestFactory(t, memoryTestConfig(t))
	if err := runMemoryShortcut(t, liveGraphScan, []string{
		"+live-scan", "--dry-run", "--as", "user", "--today", "--options-json", "not-json",
	}, f2, stdout2); err == nil {
		t.Fatal("expected invalid --options-json error")
	}

	f3, stdout3, _, _ := cmdutil.TestFactory(t, memoryTestConfig(t))
	if err := runMemoryShortcut(t, liveGraphScan, []string{
		"+live-scan", "--dry-run", "--as", "user", "--today", "--max-pages", "0",
	}, f3, stdout3); err == nil {
		t.Fatal("expected invalid --max-pages=0 error")
	}

	f4, stdout4, _, _ := cmdutil.TestFactory(t, memoryTestConfig(t))
	if err := runMemoryShortcut(t, liveGraphNeighbors, []string{
		"+live-neighbors", "--dry-run", "--as", "user", "--id", "calendar:ev1", "--options-json", `{"max_neighbors":10}`,
	}, f4, stdout4); err != nil {
		t.Fatalf("valid neighbors options-json failed: %v", err)
	}
}

func TestLiveGraphDrainsOverlappingPagesAndHonorsMaxPages(t *testing.T) {
	row := map[string]any{"node_id": "n"}
	page := map[string]any{"nodes": []any{row}, "edges": []any{}, "cursor": "second", "has_more": true}
	body := map[string]any{"start_ms": int64(10)}
	got, err := collectLiveGraph(page, body, 5, func() (map[string]any, error) {
		if body["cursor"] != "second" || body["start_ms"] != int64(10) {
			t.Fatal(body)
		}
		return map[string]any{"nodes": []any{row, map[string]any{"node_id": "m"}}, "edges": []any{map[string]any{"edge_id": "e"}}, "has_more": false}, nil
	})
	if err != nil || len(got["nodes"].([]any)) != 2 || len(got["edges"].([]any)) != 1 || got["has_more"] != false {
		t.Fatalf("%v: %v", got, err)
	}
	if _, err = collectLiveGraph(page, map[string]any{"cursor": "second"}, 5, nil); err == nil {
		t.Fatal("expected repeated cursor error")
	}

	// Verify maxPages=1 stops after first page while preserving has_more and cursor.
	bounded, err := collectLiveGraph(page, map[string]any{"start_ms": int64(10)}, 1, func() (map[string]any, error) {
		t.Fatal("next() should not be called when maxPages=1 is reached")
		return nil, nil
	})
	if err != nil {
		t.Fatalf("bounded collectLiveGraph failed: %v", err)
	}
	if bounded["has_more"] != true || bounded["cursor"] != "second" {
		t.Fatalf("expected has_more=true cursor=second, got %v", bounded)
	}
}

func TestLiveGraphSourcesFlagMentionsNineSources(t *testing.T) {
	for _, fl := range liveGraphScan.Flags {
		if fl.Name == "sources" {
			if !strings.Contains(fl.Desc, "all nine") {
				t.Fatalf("sources flag desc = %q, want mention of all nine", fl.Desc)
			}
			return
		}
	}
	t.Fatal("sources flag not found on liveGraphScan")
}

func TestLiveGraphInferAllSourcePrefixes(t *testing.T) {
	cases := map[string]string{
		"approval:a1": "approval",
		"base:b1":     "base",
		"calendar:c1": "calendar",
		"doc:d1":      "doc",
		"im:i1":       "im",
		"mail:m1":     "mail",
		"meeting:mt1": "meeting",
		"sheets:s1":   "sheets",
		"task:t1":     "task",
		"no_colon_id": "",
		"other:xyz":   "",
	}
	for id, want := range cases {
		if got := inferLiveGraphSourceFromID(id); got != want {
			t.Fatalf("inferLiveGraphSourceFromID(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestLiveGraphExecuteAgainstMockOGW(t *testing.T) {
	t.Setenv(envMemoryTTEnv, "ppe_lgs")

	allScopes := strings.Join(append([]string{memoryScope}, liveGraphAllDownstreamScopes...), " ")
	newFactory := func() (*cmdutil.Factory, *bytes.Buffer, *httpmock.Registry) {
		cfg := memoryTestConfig(t)
		f, stdout, _, reg := cmdutil.TestFactory(t, cfg)
		f.Credential = credential.NewCredentialProvider(
			nil,
			&staticAccountResolver{cfg: cfg},
			&staticLiveGraphTokenResolver{scopes: allScopes},
			nil,
		)
		return f, stdout, reg
	}

	f1, out1, reg1 := newFactory()
	scanStub := &httpmock.Stub{
		Method: "POST",
		URL:    "/open-apis/search/v2/memory_hub/live_graph/scan",
		Body: map[string]any{
			"code": 0,
			"msg":  "ok",
			"data": map[string]any{
				"nodes":    []any{map[string]any{"node_id": "calendar:ev1", "kind": "calendar_event", "source_id": "ev1", "event_time_ms": 1796054400000}},
				"edges":    []any{},
				"has_more": false,
				"source_status": map[string]any{
					"calendar": map[string]any{"status": "ok", "evaluated": 1, "returned": 1},
				},
			},
		},
	}
	reg1.Register(scanStub)
	if err := runMemoryShortcut(t, liveGraphScan, []string{"+live-scan", "--as", "user", "--today", "--sources", "calendar"}, f1, out1); err != nil {
		t.Fatalf("live-scan failed: %v", err)
	}
	if !strings.Contains(out1.String(), "calendar:ev1") {
		t.Fatalf("unexpected live-scan output: %s", out1.String())
	}
	if got := scanStub.CapturedHeaders.Get("Authorization"); got != "Bearer u-test-token" {
		t.Fatalf("Authorization header = %q, want Bearer u-test-token", got)
	}
	assertMemoryLaneHeader(t, scanStub.CapturedHeaders, "ppe_lgs")

	f2, out2, reg2 := newFactory()
	detailStub := &httpmock.Stub{
		Method: "POST",
		URL:    "/open-apis/search/v2/memory_hub/live_graph/detail",
		Body: map[string]any{
			"code": 0,
			"msg":  "ok",
			"data": map[string]any{
				"items": []any{map[string]any{"id": "calendar:ev1", "kind": "calendar_event", "data_json": `{"title":"Sync"}`}},
			},
		},
	}
	reg2.Register(detailStub)
	if err := runMemoryShortcut(t, liveGraphDetail, []string{"+live-detail", "--as", "user", "--id", "calendar:ev1", "--body"}, f2, out2); err != nil {
		t.Fatalf("live-detail failed: %v", err)
	}
	if !strings.Contains(out2.String(), "calendar:ev1") {
		t.Fatalf("unexpected live-detail output: %s", out2.String())
	}

	f3, out3, reg3 := newFactory()
	neighborsStub := &httpmock.Stub{
		Method: "POST",
		URL:    "/open-apis/search/v2/memory_hub/live_graph/neighbors",
		Body: map[string]any{
			"code": 0,
			"msg":  "ok",
			"data": map[string]any{
				"nodes":         []any{map[string]any{"node_id": "im:day1", "kind": "im_day", "source_id": "c1", "event_time_ms": 1796054400000}},
				"edges":         []any{map[string]any{"edge_id": "e1", "relation_type": "related", "from_node_id": "calendar:ev1", "to_node_id": "im:day1", "event_time_ms": 1796054400000}},
				"has_more":      false,
				"source_status": map[string]any{"seed": map[string]any{"status": "ok", "evaluated": 1, "returned": 1}},
			},
		},
	}
	reg3.Register(neighborsStub)
	if err := runMemoryShortcut(t, liveGraphNeighbors, []string{"+live-neighbors", "--as", "user", "--id", "calendar:ev1", "--today"}, f3, out3); err != nil {
		t.Fatalf("live-neighbors failed: %v", err)
	}
	if !strings.Contains(out3.String(), "im:day1") {
		t.Fatalf("unexpected live-neighbors output: %s", out3.String())
	}
}
