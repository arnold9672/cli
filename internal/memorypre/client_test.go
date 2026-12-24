// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memorypre

import (
	"net/http"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRejectUnexpectedDestination(t *testing.T) {
	guard := preTransport{path: TrajectoryPath, base: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("escaped route"); return nil, nil })}
	for _, url := range []string{"https://open.feishu.cn" + TrajectoryPath, BaseURL + TrajectoryPath + "?x-tt-env=prod", BaseURL + "/anything"} {
		req, _ := http.NewRequest("POST", url, nil)
		if _, err := guard.RoundTrip(req); err == nil {
			t.Fatal("unexpected URL accepted")
		}
	}
}
