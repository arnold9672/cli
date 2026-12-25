// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/internal/output"
	"code.byted.org/lark_search/larksuite-cli/internal/vfs"
)

const namedUser = `{"id":"ou_first","display_info":"<h>小明</h>\nDesign\n[recent]","meta_data":{"is_cross_tenant":false,"i18n_names":{"zh_cn":"小明","en_us":"Alex Li"},"enterprise_mail_address":"a@example.com","description":"private-signature"}}`

func TestNameDownload(t *testing.T) {
	cmdutil.TestChdir(t, t.TempDir())
	calls := 0
	_, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			if req.URL.String() != baseURL+contactPath+"?page_size=30" || req.Header.Get("X-Tt-Env") != lane || req.Header.Get("Authorization") != "Bearer test-token" {
				t.Fatal("wrong contact route or identity")
			}
			var lookup struct {
				Query  string
				Filter map[string]bool
			}
			if json.NewDecoder(req.Body).Decode(&lookup) != nil || lookup.Query != "alex li" || !lookup.Filter["exclude_outer_contact"] {
				t.Fatal("wrong name lookup")
			}
			return response(200, `{"code":0,"data":{"items":[`+namedUser+`],"has_more":false}}`), nil
		}
		if r := windowRequest(t, req); r.Target != "ou_first" || r.Mode != "download" {
			t.Fatal("expected the single exact match in every window")
		}
		return success(`{"items":[],"has_more":false}`), nil
	}, "--user_name", " alex li ", "--sources", "im", "--end", "1798387200001", "--output", "out")
	if err != nil || calls != 3 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestNameDownloadRequiresSelection(t *testing.T) {
	second := `{"id":"ou_second","meta_data":{"is_cross_tenant":false,"i18n_names":{"zh_cn":"小明"},"mail_address":"b@example.com"}}`
	external := `{"id":"ou_external","meta_data":{"is_cross_tenant":true,"i18n_names":{"zh_cn":"小明"}}}`
	for _, tc := range []struct {
		name, query, items string
		more               bool
		count              int
	}{
		{"ambiguous", "小明", namedUser + "," + second + "," + external, false, 2},
		{"one exact plus fuzzy", "小明", namedUser + "," + strings.ReplaceAll(second, "小明", "小明明"), false, 2},
		{"fuzzy", "小", namedUser, false, 1},
		{"incomplete", "小明", namedUser, true, 1},
		{"duplicate", "小明", namedUser + "," + namedUser, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmdutil.TestChdir(t, t.TempDir())
			calls := 0
			out, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.Path != contactPath {
					t.Fatal("export before confirmation")
				}
				return response(200, `{"code":0,"data":{"items":[`+tc.items+`],"has_more":`+strconv.FormatBool(tc.more)+`}}`), nil
			}, "--user_name", tc.query, "--sources", "im", "--output", "out")
			var w bytes.Buffer
			if calls != 1 || out != "" || !errs.IsConfirmationRequired(err) || output.ExitCodeOf(err) != 10 || !output.WriteTypedErrorEnvelope(&w, err, "user") {
				t.Fatalf("expected confirmation only: %v", err)
			}
			var v struct {
				Error struct {
					Action     string
					LogID      string `json:"log_id"`
					HasMore    bool   `json:"has_more"`
					Candidates []map[string]string
				}
			}
			if json.Unmarshal(w.Bytes(), &v) != nil || v.Error.Action != "select_user" || v.Error.LogID != "test-log" || v.Error.HasMore != tc.more || len(v.Error.Candidates) != tc.count {
				t.Fatal(w.String())
			}
			c := v.Error.Candidates[0]
			if c["name"] != "小明" || c["department"] != "Design" || c["open_id"] != "ou_first" || c["email"] != "a@example.com" || strings.Contains(w.String(), "private-signature") || strings.Contains(w.String(), "ou_external") {
				t.Fatal(w.String())
			}
			if _, err := vfs.Stat("out"); err == nil {
				t.Fatal("created output before user selection")
			}
		})
	}
}

func TestNameDownloadRejectsUnverified(t *testing.T) {
	cmdutil.TestChdir(t, t.TempDir())
	for _, data := range []string{
		`{"items":[],"has_more":false}`,
		`{"items":[` + namedUser + `]}`,
		`{"items":[` + strings.Replace(namedUser, "false", "true", 1) + `],"has_more":false}`,
		`{"items":[` + strings.Replace(namedUser, "false", "null", 1) + `],"has_more":false}`,
		`{"items":[` + strings.Replace(namedUser, "ou_first", "123", 1) + `],"has_more":false}`,
	} {
		out, err := run(t, "download", func(req *http.Request) (*http.Response, error) {
			if req.URL.Path != contactPath {
				t.Fatal("attempted export with unresolved target")
			}
			return response(200, `{"code":0,"data":`+data+`}`), nil
		}, "--user_name", "小明", "--sources", "im", "--output", "out")
		var v *errs.ValidationError
		if !errors.As(err, &v) || v.Param != "--user_name" || v.Subtype != errs.SubtypeFailedPrecondition || v.LogID != "test-log" || out != "" {
			t.Fatalf("unexpected result: %v", err)
		}
	}
}

func TestNameFlags(t *testing.T) {
	for _, args := range [][]string{{"--user_name="}, {"--user_name", "  "}, {"--user_name", "a\nb"}, {"--user_name", "A", "--user", "ou_example"}} {
		out, err := run(t, "download", nil, append(args, "--dry-run", "--sources", "im", "--output", "out")...)
		var v *errs.ValidationError
		if !errors.As(err, &v) || v.Param != "--user_name" || v.Subtype != errs.SubtypeInvalidArgument || out != "" {
			t.Fatal(err)
		}
	}
	if _, err := run(t, "query", nil, "--user_name", "A", "--dry-run"); !errs.IsValidation(err) {
		t.Fatal("query is self-only")
	}
}
