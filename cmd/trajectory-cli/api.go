// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/client"
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/internal/core"
	"code.byted.org/lark_search/larksuite-cli/internal/credential"
	"code.byted.org/lark_search/larksuite-cli/internal/errclass"
	"code.byted.org/lark_search/larksuite-cli/internal/output"
)

const (
	baseURL = "https://open.feishu-pre.cn"
	path    = "/open-apis/search/v2/memory_hub/trajectory_query"
	lane    = "ppe_trajectory_real_time"
)

func headers() map[string]string {
	return map[string]string{"Content-Type": "application/json", "X-TT-Env": lane, "X-Use-PPE": "1", "X-Schedule-Vdc": "hl"}
}

// This client is dedicated to the trajectory route. Never retarget the shared OAuth client.
type preTransport struct{ base http.RoundTripper }

func (p preTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPost || req.URL.String() != baseURL+path || req.Host != req.URL.Host {
		return nil, errs.NewNetworkError(errs.SubtypeNetworkTransport, "refusing unexpected trajectory destination")
	}
	req = req.Clone(req.Context())
	for k, v := range headers() {
		req.Header.Set(k, v)
	}
	return p.base.RoundTrip(req)
}

type page struct {
	Items    []map[string]any `json:"items"`
	More     *bool            `json:"has_more"`
	Token    string           `json:"page_token,omitempty"`
	Statuses []status         `json:"source_statuses,omitempty"`
	Coverage []map[string]any `json:"coverages,omitempty"`
	LogID    string           `json:"log_id,omitempty"`
}
type status struct {
	Source string `json:"source"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

type caller func(context.Context, request) (page, error)

func newCaller(ctx context.Context, f *cmdutil.Factory) (caller, error) {
	acct, err := f.Credential.ResolveAccount(ctx)
	if err != nil {
		return nil, err
	}
	if err = f.CheckStrictMode(ctx, core.AsUser); err != nil {
		return nil, err
	}
	base, err := f.HttpClient()
	if err != nil {
		return nil, err
	}
	// Keep the CLI's credential provider and security middleware, without using
	// the general-purpose SDK's configurable domain or following redirects.
	hc := &http.Client{Transport: preTransport{base.Transport}, Timeout: base.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sdk := lark.NewClient(acct.AppID, credential.RuntimeAppSecret(acct.AppSecret),
		lark.WithEnableTokenCache(false), lark.WithLogLevel(larkcore.LogLevelError),
		lark.WithOpenBaseUrl(baseURL), lark.WithHttpClient(hc))
	api := client.APIClient{SDK: sdk, Config: acct.ToCliConfig(), Credential: f.Credential, ErrOut: f.IOStreams.ErrOut}
	return func(ctx context.Context, r request) (page, error) {
		resp, err := api.DoAPI(ctx, client.RawApiRequest{Method: "POST", URL: path, Data: r, As: core.AsUser})
		if err != nil {
			return page{}, err
		}
		id := resp.Header.Get("X-Tt-Logid")
		var result struct {
			Code *int `json:"code"`
			Data *struct {
				page
				Nested *page `json:"data"`
			} `json:"data"`
		}
		dec := json.NewDecoder(bytes.NewReader(resp.RawBody))
		dec.UseNumber()
		if err := dec.Decode(&result); err != nil || result.Code == nil || !json.Valid(resp.RawBody) {
			return page{}, errs.NewInternalError(errs.SubtypeInvalidResponse, "invalid trajectory response (HTTP %d)", resp.StatusCode).WithLogID(id).WithCause(err)
		}
		if *result.Code != 0 {
			var body map[string]any
			if err := json.Unmarshal(resp.RawBody, &body); err != nil {
				return page{}, badPage(id)
			}
			if id != "" {
				body["log_id"] = id
			}
			return page{}, errclass.BuildAPIError(body, errclass.ClassifyContext{Identity: "user", Brand: string(acct.Brand), AppID: acct.AppID, LarkCmd: "trajectory-cli " + r.Mode})
		}
		if env := resp.Header.Get("X-Tt-Env"); env != "" && env != lane {
			return page{}, errs.NewInternalError(errs.SubtypeInvalidResponse, "unexpected trajectory environment").WithLogID(id)
		}
		if result.Data == nil {
			return page{}, badPage(id)
		}
		// PRE wraps the RPC response's data field in the gateway data envelope.
		p := &result.Data.page
		if result.Data.Nested != nil {
			if p.Items != nil {
				return page{}, badPage(id)
			}
			p = result.Data.Nested
		}
		if resp.StatusCode != http.StatusOK || p.Items == nil || p.More == nil || *p.More != (p.Token != "") || *p.More && p.Token == r.Page {
			return page{}, badPage(id)
		}
		p.LogID = id
		for _, item := range p.Items {
			if str(item, "trajectory_id") == "" || str(item, "pack_status") == "" {
				return page{}, badPage(id)
			}
			if v, ok := item["contents"]; ok {
				if _, ok := v.([]any); !ok {
					return page{}, badPage(id)
				}
			}
			if v, ok := item["content_page_token"]; ok {
				if _, ok := v.(string); !ok {
					return page{}, badPage(id)
				}
			}
		}
		scan := output.ScanForSafety("trajectory-cli "+r.Mode, p, f.IOStreams.ErrOut)
		if scan.Blocked {
			return page{}, scan.BlockErr
		}
		output.WriteAlertWarning(f.IOStreams.ErrOut, scan.Alert)
		return *p, nil
	}, nil
}

func str(obj map[string]any, key string) string { s, _ := obj[key].(string); return s }

func badPage(id string) error {
	return errs.NewInternalError(errs.SubtypeInvalidResponse, "invalid trajectory page or inconsistent cursor").WithLogID(id)
}
