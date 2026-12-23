// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/internal/vfs"
)

const match = `{"id":"ou_target","meta_data":{"enterprise_mail_address":"Person@example.com","is_cross_tenant":false}}`

func TestEmailDownload(t *testing.T) {
	cmdutil.TestChdir(t, t.TempDir())
	calls := 0
	out, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "POST" || req.Header.Get("Authorization") != "Bearer test-token" || req.Header.Get("X-Tt-Env") != lane || req.Header.Get("X-Use-PPE") != "1" || req.Header.Get("X-Schedule-Vdc") != "hl" {
			t.Fatal("unexpected identity or route")
		}
		if calls == 1 {
			if req.URL.String() != "https://open.feishu-pre.cn/open-apis/contact/v3/users/search?page_size=30" {
				t.Fatal("unexpected lookup URL")
			}
			var body struct {
				Query  string
				Filter map[string]bool
			}
			if json.NewDecoder(req.Body).Decode(&body) != nil || body.Query != "person@example.com" || !body.Filter["exclude_outer_contact"] {
				t.Fatal("bad filter")
			}
			return response(200, `{"code":0,"data":{"items":[{"id":"ou_fuzzy","meta_data":{"mail_address":"other@example.com","is_cross_tenant":false}},`+match+`],"has_more":false}}`), nil
		}
		if req.URL.String() != baseURL+path {
			t.Fatal("lookup repeated")
		}
		r := windowRequest(t, req)
		if r.Target != "ou_target" || r.Mode != "download" || r.Start != testStart+int64(calls-2)*windowMS {
			t.Fatal("lost resolved target")
		}
		return success(`{"items":[],"has_more":false}`), nil
	}, "--sources", "im", "--user", "person@example.com", "--end", "1798387200001", "--output", "out")
	if err != nil || calls != 3 || strings.Contains(out, "example.com") {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestEmailDownloadRefusesUnverifiedTarget(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"no match", `{"code":0,"data":{"items":[],"has_more":false}}`},
		{"fuzzy", `{"code":0,"data":{"items":[{"id":"ou_1","meta_data":{"mail_address":"other@example.com","is_cross_tenant":false}}],"has_more":false}}`},
		{"ambiguous", `{"code":0,"data":{"items":[` + match + `,{"id":"ou_2","meta_data":{"mail_address":"person@example.com","is_cross_tenant":false}}],"has_more":false}}`},
		{"external", `{"code":0,"data":{"items":[{"id":"ou_1","meta_data":{"mail_address":"person@example.com","is_cross_tenant":true}}],"has_more":false}}`},
		{"missing tenant", `{"code":0,"data":{"items":[{"id":"ou_1","meta_data":{"mail_address":"person@example.com"}}],"has_more":false}}`},
		{"partial", `{"code":0,"data":{"items":[` + match + `],"has_more":true}}`},
		{"denied", `{"code":99991672,"msg":"access denied"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmdutil.TestChdir(t, t.TempDir())
			n := 0
			out, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
				n++
				if req.URL.Path != contactPath {
					t.Fatal("unexpected download")
				}
				return response(200, tc.body), nil
			}, "--user", "person@example.com", "--sources", "im", "--output", "out")
			p, ok := errs.ProblemOf(err)
			if !ok || p.LogID != "test-log" || n != 1 || out != "" {
				t.Fatalf("got %v", err)
			}
			if v, valid := err.(*errs.ValidationError); tc.name != "denied" && (!valid || p.Subtype != errs.SubtypeFailedPrecondition || v.Param != "--user") {
				t.Fatal(err)
			}
			if _, err := vfs.Stat("out"); err == nil {
				t.Fatal("created output before resolving target")
			}
		})
	}
}

func TestEmailInput(t *testing.T) {
	for _, v := range []string{"name <person@example.com>", "person@", "one@test.com,two@test.com", "@example.com", ""} {
		_, err := run(t, "download", nil, "--user", v, "--sources", "im", "--output", "out", "--dry-run")
		if p, ok := err.(*errs.ValidationError); !ok || p.Param != "--user" || p.Subtype != errs.SubtypeInvalidArgument {
			t.Fatal(err)
		}
	}
}
