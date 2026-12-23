// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/internal/vfs"
)

const testStart int64 = 1797782400000

func windowRequest(t *testing.T, req *http.Request) request {
	t.Helper()
	var r request
	if err := json.NewDecoder(req.Body).Decode(&r); err != nil {
		t.Fatal(err)
	}
	if r.End <= r.Start || r.End-r.Start > windowMS {
		t.Fatalf("invalid window %+v", r)
	}
	return r
}

func TestWindowQueryContinuation(t *testing.T) {
	const end = "1798992000001" // 14 days + 1 ms
	calls := 0
	mock := func(req *http.Request) (*http.Response, error) {
		r := windowRequest(t, req)
		calls++
		if !r.Content || r.Mode != "query" {
			t.Fatal("lost flags")
		}
		switch calls {
		case 1:
			if r.Start != testStart || r.End != testStart+windowMS || r.Size != 2 {
				t.Fatal(r)
			}
			return success(`{"items":[{"trajectory_id":"a","pack_status":"success"}],"has_more":false}`), nil
		case 2:
			if r.Start != testStart+windowMS || r.End != testStart+2*windowMS || r.Size != 1 {
				t.Fatal(r)
			}
			return success(`{"items":[{"trajectory_id":"b","pack_status":"ready","content_page_token":"detail"}],"has_more":true,"page_token":"next"}`), nil
		case 3:
			if r.Start != testStart+windowMS || r.Size != 1 || r.Detail != "detail" || r.Page != "" {
				t.Fatal(r)
			}
			return success(`{"items":[{"trajectory_id":"b","pack_status":"success"}],"has_more":false}`), nil
		case 4:
			if r.Start != testStart+windowMS || r.Size != 1 || r.Page != "next" || r.Detail != "" {
				t.Fatal(r)
			}
			return success(`{"items":[],"has_more":false}`), nil
		case 5:
			if r.Start != testStart+2*windowMS || r.End != r.Start+1 || r.Size != 2 || r.Page != "" {
				t.Fatal(r)
			}
			return success(`{"items":[{"trajectory_id":"c","pack_status":"success"}],"has_more":false}`), nil
		}
		t.Fatal("unexpected call")
		return nil, nil
	}
	query := func(args ...string) page {
		out, err := run(t, "query", mock, append([]string{"--end", end, "--page-size", "2", "--content"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		var body struct{ Data page }
		if err := json.Unmarshal([]byte(out), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data
	}
	first := query()
	if len(first.Items) != 2 || !*first.More || first.Token == "" || str(first.Items[0], "trajectory_id") != "a" || str(first.Items[1], "trajectory_id") != "b" {
		t.Fatal(first)
	}
	detail := str(first.Items[1], "content_page_token")
	d := query("--content-page-token", detail)
	if *d.More || calls != 3 || len(d.Items) != 1 {
		t.Fatal(d)
	}
	for _, args := range [][]string{{"--page-token", detail}, {"--content-page-token", first.Token}, {"--page-token", first.Token, "--sources", "doc"}, {"--page-token", "bad"}} {
		_, err := run(t, "query", nil, append([]string{"--end", end, "--page-size", "2", "--content"}, args...)...)
		if p, ok := errs.ProblemOf(err); !ok || p.Subtype != errs.SubtypeInvalidArgument {
			t.Fatal(err)
		}
	}
	last := query("--page-token", first.Token)
	if *last.More || last.Token != "" || len(last.Items) != 1 || str(last.Items[0], "trajectory_id") != "c" || calls != 5 {
		t.Fatal(last)
	}
}

func TestExactWindowPageBoundary(t *testing.T) {
	full := request{Start: testStart, End: testStart + 2*windowMS, Size: 1}
	calls := 0
	call := func(_ context.Context, r request) (page, error) {
		if r.Start != testStart+int64(calls)*windowMS || r.End != r.Start+windowMS || r.Page != "" {
			t.Fatal(r)
		}
		calls++
		return page{Items: []map[string]any{{"trajectory_id": "item"}}, More: new(bool)}, nil
	}
	for i := 1; i <= 2; i++ {
		r, err := firstWindow(full)
		if err != nil {
			t.Fatal(err)
		}
		p, err := queryPage(context.Background(), call, full, r)
		if err != nil || calls != i || *p.More != (i == 1) || (p.Token != "") != *p.More {
			t.Fatalf("%+v %v", p, err)
		}
		full.Page = p.Token
	}
}

func TestDownloadWindows(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail bool
	}{{"complete", false}, {"interrupted", true}} {
		t.Run(tc.name, func(t *testing.T) {
			cmdutil.TestChdir(t, t.TempDir())
			calls := 0
			out, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
				r := windowRequest(t, req)
				start := testStart + int64(calls/2)*windowMS
				if r.Start != start || r.End != min(start+windowMS, testStart+32*86400000) || r.Mode != "download" || r.Target != "ou_demo" {
					t.Fatal(r)
				}
				calls++
				if calls == 3 && tc.fail {
					return response(502, `{"code":1271045,"msg":"unavailable"}`), nil
				}
				if calls%2 == 1 {
					if r.Page != "" {
						t.Fatal(r)
					}
					return success(`{"items":[],"has_more":true,"page_token":"reused"}`), nil
				}
				if r.Page != "reused" {
					t.Fatal(r)
				}
				return success(`{"items":[{"trajectory_id":"event","pack_status":"not_requested"}],"has_more":false}`), nil
			}, "--sources", "im", "--user", "ou_demo", "--end", "1800547200000", "--output", "result")
			if tc.fail != (err != nil) || tc.fail && out != "" {
				t.Fatalf("%s %v", out, err)
			}
			data, err := vfs.ReadFile("result/manifest.json")
			var m manifest
			if err != nil || json.Unmarshal(data, &m) != nil {
				t.Fatalf("%s %v", data, err)
			}
			if tc.fail {
				if m.Finished || calls != 3 || m.Count != 1 || m.File != "items.partial.jsonl" {
					t.Fatal(m)
				}
			} else if !m.Finished || calls != 10 || m.Pages != 10 || m.Count != 5 || m.File != "items.jsonl" {
				t.Fatal(m)
			}
			b, err := vfs.ReadFile("result/" + m.File)
			if err != nil || bytes.Count(b, []byte("\n")) != m.Count {
				t.Fatal(err)
			}
		})
	}
}
