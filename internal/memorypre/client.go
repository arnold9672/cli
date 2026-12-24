// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memorypre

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
)

const (
	BaseURL        = "https://open.feishu-pre.cn"
	TrajectoryPath = "/open-apis/search/v2/memory_hub/trajectory_query"
	Lane           = "ppe_trajectory_real_time"
)

func Headers() map[string]string {
	return map[string]string{"Content-Type": "application/json", "X-TT-Env": Lane, "X-Use-PPE": "1", "X-Schedule-Vdc": "hl"}
}

// Each client accepts only its operation and the same-application contact lookup.
type preTransport struct {
	base http.RoundTripper
	path string
}

func (p preTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	dest := req.URL.String()
	if req.Method != http.MethodPost || (dest != BaseURL+p.path && dest != BaseURL+ContactPath+"?page_size=30") || req.Host != req.URL.Host {
		return nil, errs.NewNetworkError(errs.SubtypeNetworkTransport, "refusing unexpected PRE destination")
	}
	req = req.Clone(req.Context())
	for k, v := range Headers() {
		req.Header.Set(k, v)
	}
	return p.base.RoundTrip(req)
}

func NewClient(ctx context.Context, f *cmdutil.Factory, path string) (*client.APIClient, error) {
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
	hc := &http.Client{Transport: preTransport{base: base.Transport, path: path}, Timeout: base.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sdk := lark.NewClient(acct.AppID, credential.RuntimeAppSecret(acct.AppSecret),
		lark.WithEnableTokenCache(false), lark.WithLogLevel(larkcore.LogLevelError),
		lark.WithOpenBaseUrl(BaseURL), lark.WithHttpClient(hc))
	return &client.APIClient{SDK: sdk, Config: acct.ToCliConfig(), Credential: f.Credential, ErrOut: f.IOStreams.ErrOut}, nil
}

func Post[T any](ctx context.Context, api *client.APIClient, command string, req client.RawApiRequest) (*T, string, error) {
	req.Method, req.As = http.MethodPost, core.AsUser
	resp, err := api.DoAPI(ctx, req)
	if err != nil {
		return nil, "", err
	}
	id := resp.Header.Get("X-Tt-Logid")
	var result struct {
		Code *int `json:"code"`
		Data *T   `json:"data"`
	}
	dec := json.NewDecoder(bytes.NewReader(resp.RawBody))
	dec.UseNumber()
	if err := dec.Decode(&result); err != nil || result.Code == nil || !json.Valid(resp.RawBody) {
		return nil, id, errs.NewInternalError(errs.SubtypeInvalidResponse, "invalid PRE response for %s (HTTP %d)", req.URL, resp.StatusCode).WithLogID(id).WithCause(err)
	}
	if *result.Code != 0 {
		var body map[string]any
		if err := json.Unmarshal(resp.RawBody, &body); err != nil {
			return nil, id, errs.NewInternalError(errs.SubtypeInvalidResponse, "invalid PRE error response").WithLogID(id)
		}
		if id != "" {
			body["log_id"] = id
		}
		return nil, id, errclass.BuildAPIError(body, errclass.ClassifyContext{Identity: "user", Brand: string(api.Config.Brand), AppID: api.Config.AppID, LarkCmd: command})
	}
	if env := resp.Header.Get("X-Tt-Env"); env != "" && env != Lane {
		return nil, id, errs.NewInternalError(errs.SubtypeInvalidResponse, "unexpected PRE environment").WithLogID(id)
	}
	if resp.StatusCode != http.StatusOK || result.Data == nil {
		return nil, id, errs.NewInternalError(errs.SubtypeInvalidResponse, "missing or invalid PRE response for %s", req.URL).WithLogID(id)
	}
	return result.Data, id, nil
}
