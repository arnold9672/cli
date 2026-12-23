// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
)

const windowMS int64 = 7 * 24 * 60 * 60 * 1000
const cursorPrefix = "tw1."

func window(full request, start int64) request {
	full.Start = start
	full.End = min(start+windowMS, full.End)
	full.Page, full.Detail = "", ""
	return full
}

// OAPI binds both kinds of cursor to the exact time window and request size.
// An empty list token denotes the start of the next window.
type windowCursor struct {
	Scope  string
	Start  int64
	Size   int
	Detail bool
	Token  string
}

// Detect accidental reuse with different filters. Authentication and permission
// checks remain on the server for every request, including window boundaries.
func cursorScope(r request) string {
	r.Page, r.Detail = "", ""
	b, _ := json.Marshal(r)
	sum := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func wrapCursor(scope string, r request, detail bool, token string) string {
	b, _ := json.Marshal(windowCursor{scope, r.Start, r.Size, detail, token})
	return cursorPrefix + base64.RawURLEncoding.EncodeToString(b)
}

func firstWindow(full request) (request, error) {
	token, flag := full.Page, "--page-token"
	if full.Detail != "" {
		token, flag = full.Detail, "--content-page-token"
	}
	if full.End-full.Start <= windowMS && !strings.HasPrefix(token, cursorPrefix) {
		return full, nil
	}
	if token == "" {
		return window(full, full.Start), nil
	}
	raw, ok := strings.CutPrefix(token, cursorPrefix)
	b, err := base64.RawURLEncoding.DecodeString(raw)
	var c windowCursor
	if !ok || err != nil || json.Unmarshal(b, &c) != nil || c.Scope != cursorScope(full) ||
		c.Start < full.Start || c.Start >= full.End || (c.Start-full.Start)%windowMS != 0 ||
		c.Size < 1 || c.Size > full.Size || c.Detail != (full.Detail != "") || c.Detail && c.Token == "" {
		return request{}, invalid(flag, "use the returned CLI token with the original range, filters and page size")
	}
	r := window(full, c.Start)
	r.Size = c.Size
	if c.Detail {
		r.Detail = c.Token
	} else {
		r.Page = c.Token
	}
	return r, nil
}

func queryPage(ctx context.Context, call caller, full, r request) (page, error) {
	if full.End-full.Start <= windowMS {
		return call(ctx, r)
	}
	scope := cursorScope(full)
	out := page{Items: make([]map[string]any, 0, full.Size)}
	for {
		if ctx.Err() != nil {
			return page{}, ctx.Err()
		}
		p, err := call(ctx, r)
		if err != nil {
			return page{}, err
		}
		if len(p.Items) > r.Size {
			return page{}, badPage(p.LogID)
		}
		for _, item := range p.Items {
			if token := str(item, "content_page_token"); token != "" {
				item["content_page_token"] = wrapCursor(scope, r, true, token)
			}
		}
		out.Items = append(out.Items, p.Items...)
		out.Statuses = append(out.Statuses, p.Statuses...)
		out.Coverage = append(out.Coverage, p.Coverage...)
		out.LogID = p.LogID
		out.More = p.More
		// Detail cursors belong to a single item, never to subsequent windows.
		if r.Detail != "" {
			if *p.More {
				return page{}, badPage(p.LogID)
			}
			return out, nil
		}
		if *p.More {
			out.Token = wrapCursor(scope, r, false, p.Token)
			return out, nil
		}
		if r.End == full.End {
			return out, nil
		}
		r = window(full, r.End)
		remaining := full.Size - len(out.Items)
		if remaining == 0 {
			*out.More = true
			out.Token = wrapCursor(scope, r, false, "")
			return out, nil
		}
		r.Size = remaining
	}
}
