// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/internal/core"
	"code.byted.org/lark_search/larksuite-cli/internal/vfs"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func run(t *testing.T, mode string, mock roundTrip, flags ...string) (string, error) {
	t.Helper()
	t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
	t.Setenv("LARKSUITE_CLI_OPEN_BASE_URL", "https://example.invalid")
	t.Setenv("LARKSUITE_CLI_MEMORY_TT_ENV", "prod")
	var out bytes.Buffer
	root := command(&out, io.Discard, func(profile string) *cmdutil.Factory {
		if mock == nil {
			t.Fatal("unexpected credential lookup")
		}
		if profile != "demo" {
			t.Fatal("profile lost")
		}
		f, _, _, _ := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app"})
		f.HttpClient = func() (*http.Client, error) { return &http.Client{Transport: mock}, nil }
		return f
	})
	root.SetArgs(append([]string{mode, "--profile", "demo", "--start", "2026-12-21T00:00:00+08:00", "--end", "1797868800000"}, flags...))
	err := root.Execute()
	return out.String(), err
}

func response(code int, s string) *http.Response {
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	h.Set("X-Tt-Logid", "test-log")
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(s))}
}
func success(body string) *http.Response { return response(200, `{"code":0,"data":{"data":`+body+`}}`) }
func requestOf(t *testing.T, r *http.Request) request {
	t.Helper()
	if r.URL.String() != "https://open.feishu-pre.cn/open-apis/search/v2/memory_hub/trajectory_query" || r.Method != "POST" || r.Header.Get("X-Use-PPE") != "1" || r.Header.Get("X-TT-Env") != "ppe_trajectory_real_time" || r.Header.Get("X-Schedule-Vdc") != "hl" || r.Header.Get("Authorization") != "Bearer test-token" {
		t.Fatal("unexpected routing or identity")
	}
	var b request
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		t.Fatal(err)
	}
	if b.Start != 1797782400000 || b.End != 1797868800000 || b.Size != 20 {
		t.Fatal("time or page size changed")
	}
	return b
}

func TestDryRunAndFlags(t *testing.T) {
	cmdutil.TestChdir(t, t.TempDir())
	out, err := run(t, "download", nil, "--sources", "im", "--user", "ou_example", "--dry-run", "--output", "result")
	if err != nil || !strings.Contains(out, `"target_user_id":"ou_example"`) || strings.Contains(out, "Authorization") {
		t.Fatalf("%s %v", out, err)
	}
	if _, err := vfs.Stat("result"); err == nil {
		t.Fatal("dry-run wrote files")
	}
	for _, args := range [][]string{
		{"query", "--user", "ou_target"}, {"query", "--page-size", "101"}, {"query", "--as", "bot"}, {"query", "--env", "prod"}, {"query", "--url", "https://example.invalid"},
		{"query", "--page-token", "list", "--content-page-token", "detail", "--content"}, {"query", "--start", "1"}, {"query", "--sources", "im,im"},
		{"download", "--sources", "im", "--user=", "--output", "out"}, {"download", "--sources", "im", "--user", "42", "--output", "out"},
		{"download", "--sources", "im", "--output", "../out"}, {"download", "--output", "out"},
	} {
		_, err := run(t, args[0], nil, args[1:]...)
		if p, ok := errs.ProblemOf(err); !ok || p.Subtype != errs.SubtypeInvalidArgument {
			t.Errorf("flags %v: %v", args, err)
		}
	}
}

func TestFixedRouteQueryAndRedirect(t *testing.T) {
	out, err := run(t, "query", func(r *http.Request) (*http.Response, error) {
		b := requestOf(t, r)
		if b.Mode != "query" || b.Page != "next" || b.Target != "" || b.Content {
			t.Fatal("wrong query")
		}
		return success(`{"has_more":false,"items":[{"trajectory_id":"a","pack_status":"not_requested","update_time_ms":9223372036854775807}]}`), nil
	}, "--page-token", "next")
	if err != nil || !strings.Contains(out, "9223372036854775807") || !strings.Contains(out, "test-log") {
		t.Fatalf("%v %s", err, out)
	}
	calls := 0
	_, err = run(t, "query", func(r *http.Request) (*http.Response, error) {
		calls++
		resp := response(307, "")
		resp.Header.Set("Location", "https://example.invalid/other")
		return resp, nil
	})
	if err == nil || calls != 1 {
		t.Fatal("redirect not rejected")
	}
	guard := preTransport{base: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("escaped route"); return nil, nil })}
	for _, url := range []string{"https://open.feishu.cn" + path, baseURL + path + "?x-tt-env=prod", baseURL + "/anything"} {
		req, _ := http.NewRequest("POST", url, nil)
		if _, err := guard.RoundTrip(req); err == nil {
			t.Fatal("unexpected URL accepted")
		}
	}
}

func TestDownloadIndependentPagination(t *testing.T) {
	cmdutil.TestChdir(t, t.TempDir())
	calls := 0
	out, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
		calls++
		b := requestOf(t, req)
		if b.Mode != "download" || b.Target != "ou_example" || !b.Content || strings.Join(b.Sources, ",") != "doc" {
			t.Fatal("lost export scope")
		}
		switch b.Page + "/" + b.Detail {
		case "/":
			return success(`{"items":[],"has_more":true,"page_token":"p2"}`), nil
		case "p2/":
			return success(`{"items":[{"trajectory_id":"a","pack_status":"ready","content_page_token":"d1"}],"has_more":true,"page_token":"p3"}`), nil
		case "/d1":
			return success(`{"items":[{"trajectory_id":"a","pack_status":"partial","contents":[{"text":"first"}],"content_page_token":"d2"}],"has_more":false}`), nil
		case "/d2":
			return success(`{"items":[{"trajectory_id":"a","pack_status":"success","contents":[{"text":"second"}]}],"has_more":false}`), nil
		case "p3/":
			return success(`{"items":[],"has_more":false,"source_statuses":[{"source":"doc","state":"success"}]}`), nil
		}
		t.Fatal("unexpected cursor")
		return nil, nil
	}, "--content", "--user", "ou_example", "--sources", "doc", "--output", "result")
	if err != nil || calls != 5 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	b, err := vfs.ReadFile("result/items.jsonl")
	if err != nil || !bytes.Contains(b, []byte("first")) || !bytes.Contains(b, []byte("second")) || bytes.Contains(b, []byte("token")) || !strings.Contains(out, `"count":1`) {
		t.Fatalf("invalid download: %s %v", out, err)
	}
	for _, name := range []string{"result", "result/manifest.json", "result/items.jsonl"} {
		info, err := vfs.Stat(name)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("not private: %s", name)
		}
	}
}

func TestDownloadCoverageGap(t *testing.T) {
	cmdutil.TestChdir(t, t.TempDir())
	_, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
		return success(`{"items":[],"has_more":false,"source_statuses":[{"source":"im","state":"no_records"}],"coverages":[{"source":"im","action":"SEND","state":"partial","reason":"waiting_partition"}]}`), nil
	}, "--sources", "im", "--output", "result")
	if p, ok := errs.ProblemOf(err); !ok || p.LogID != "test-log" {
		t.Fatalf("expected incomplete export with log ID, got %v", err)
	}
	data, err := vfs.ReadFile("result/manifest.json")
	var m manifest
	want := coverageGap{Source: "im", Action: "SEND", State: "partial", Reason: "waiting_partition", LogID: "test-log"}
	if err != nil || json.Unmarshal(data, &m) != nil || !m.Finished || m.File != "items.partial.jsonl" ||
		m.Coverage != "partial" || m.FirstGap == nil || *m.FirstGap != want {
		t.Fatalf("missing coverage details: %s, %v", data, err)
	}
}

func TestIncompleteDownload(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"missing cursor", `{"items":[],"has_more":true}`},
		{"missing flag", `{"items":[]}`},
		{"repeated cursor", `{"items":[],"has_more":true,"page_token":"p2"}`},
		{"partial source", `{"items":[],"has_more":false,"source_statuses":[{"source":"im","state":"partial"}]}`},
		{"upstream", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmdutil.TestChdir(t, t.TempDir())
			out, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
				b := requestOf(t, req)
				if b.Target != "" {
					t.Fatal("unexpected target")
				}
				if b.Page == "" {
					return success(`{"items":[{"trajectory_id":"a","pack_status":"not_requested"}],"has_more":true,"page_token":"p2"}`), nil
				}
				if tc.body == "" {
					return response(502, `{"code":1271045,"msg":"trajectory unavailable"}`), nil
				}
				return success(tc.body), nil
			}, "--sources", "im", "--output", "result")
			if err == nil || out != "" {
				t.Fatal("reported complete")
			}
			if tc.body == "" {
				if p, ok := errs.ProblemOf(err); !ok || p.LogID != "test-log" {
					t.Fatalf("missing log ID %v", err)
				}
			}
			if _, err := vfs.Stat("result/items.jsonl"); err == nil {
				t.Fatal("promoted partial output")
			}
			b, err := vfs.ReadFile("result/items.partial.jsonl")
			if err != nil || !bytes.Contains(b, []byte("trajectory_id")) {
				t.Fatal("lost first page")
			}
		})
	}
}

func TestRejectWrongEnvironmentAndContent(t *testing.T) {
	for _, tc := range []struct{ name, env, detail string }{
		{"environment", "prod", ""},
		{"cross-item", "", "wrong"},
		{"repeating-detail", "", "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmdutil.TestChdir(t, t.TempDir())
			calls := 0
			_, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > 2 {
					t.Fatal("unbounded content pagination")
				}
				b := requestOf(t, req)
				id := "a"
				if b.Detail != "" {
					id = tc.detail
				}
				resp := success(`{"items":[{"trajectory_id":"` + id + `","pack_status":"ready","content_page_token":"cursor"}],"has_more":false}`)
				resp.Header.Set("X-Tt-Env", tc.env)
				return resp, nil
			}, "--sources", "doc", "--content", "--output", "out")
			if p, ok := errs.ProblemOf(err); !ok || p.Subtype != errs.SubtypeInvalidResponse {
				t.Fatalf("unexpected error %v", err)
			}
			if _, err := vfs.Stat("out/items.jsonl"); err == nil {
				t.Fatal("unsafe output promoted")
			}
			if tc.env != "" && calls != 1 {
				t.Fatal("wrong environment accepted")
			}
		})
	}
}
