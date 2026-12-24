// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"context"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/client"
	"code.byted.org/lark_search/larksuite-cli/internal/memorypre"
	"code.byted.org/lark_search/larksuite-cli/internal/output"
)

const (
	baseURL     = memorypre.BaseURL
	path        = memorypre.TrajectoryPath
	lane        = memorypre.Lane
	contactPath = memorypre.ContactPath
)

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

func trajectoryCaller(api *client.APIClient) caller {
	type pageData struct {
		page
		Nested *page `json:"data"`
	}
	return func(ctx context.Context, r request) (page, error) {
		data, id, err := memorypre.Post[pageData](ctx, api, "trajectory-cli "+r.Mode, client.RawApiRequest{URL: path, Data: r})
		if err != nil {
			return page{}, err
		}
		// PRE wraps the RPC response's data field in the gateway data envelope.
		p := &data.page
		if data.Nested != nil {
			if p.Items != nil {
				return page{}, badPage(id)
			}
			p = data.Nested
		}
		if p.Items == nil || p.More == nil || *p.More != (p.Token != "") || *p.More && p.Token == r.Page {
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
		scan := output.ScanForSafety("trajectory-cli "+r.Mode, p, api.ErrOut)
		if scan.Blocked {
			return page{}, scan.BlockErr
		}
		output.WriteAlertWarning(api.ErrOut, scan.Alert)
		return *p, nil
	}
}

func str(obj map[string]any, key string) string { s, _ := obj[key].(string); return s }

func badPage(id string) error {
	return errs.NewInternalError(errs.SubtypeInvalidResponse, "invalid trajectory page or inconsistent cursor").WithLogID(id)
}
