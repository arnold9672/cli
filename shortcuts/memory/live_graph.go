// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"code.byted.org/lark_search/larksuite-cli/shortcuts/common"
)

const (
	liveGraphDefaultMaxPages = 20
	liveGraphMaxAllowedPages = 100
	liveGraphRequestTimeout  = 125 * time.Second
)

// liveGraphSourceScopes maps each OpenAPI-backed live graph source to its minimal
// read-only user scopes. Sources backed by internal RPC (im, doc, meeting) only
// require the entry scope (memory:hub).
var liveGraphSourceScopes = map[string][]string{
	"approval": {
		"approval:instance:read",
		"approval:task:read",
	},
	"base": {
		"search:docs:read",
		"wiki:node:read",
		"base:table:read",
		"base:field:read",
		"base:record:read",
		"base:history:read",
	},
	"calendar": {
		"calendar:calendar:read",
		"calendar:calendar.event:read",
	},
	"doc": {},
	"im":  {},
	"mail": {
		"mail:user_mailbox.message:readonly",
		"mail:user_mailbox.message.subject:read",
		"mail:user_mailbox.message.address:read",
		"mail:user_mailbox.message.body:read",
	},
	"meeting": {},
	"sheets": {
		"search:docs:read",
		"sheets:spreadsheet:read",
	},
	"task": {
		"task:task:read",
		"task:comment:read",
	},
}

// liveGraphAllDownstreamScopes is the deterministic union of all downstream read
// scopes across the 6 OpenAPI-backed live graph sources. Declaring these as
// ConditionalScopes ensures `auth login --domain memory` requests all of them
// up front while runtime preflight checks only the scopes needed for the requested
// sources or node IDs.
var liveGraphAllDownstreamScopes = []string{
	"search:docs:read",
	"wiki:node:read",
	"calendar:calendar:read",
	"calendar:calendar.event:read",
	"approval:instance:read",
	"approval:task:read",
	"base:table:read",
	"base:field:read",
	"base:record:read",
	"base:history:read",
	"mail:user_mailbox.message:readonly",
	"mail:user_mailbox.message.subject:read",
	"mail:user_mailbox.message.address:read",
	"mail:user_mailbox.message.body:read",
	"sheets:spreadsheet:read",
	"task:task:read",
	"task:comment:read",
}

func liveGraphShortcut(action string, flags ...common.Flag) common.Shortcut {
	path := memoryAPIBasePath + "/live_graph/" + action
	windowFlags := []common.Flag{
		{Name: "today", Type: "bool", Desc: "Use today's local calendar day"},
		{Name: "start-ms", Desc: "Inclusive Unix timestamp in milliseconds"},
		{Name: "end-ms", Desc: "Exclusive Unix timestamp in milliseconds"},
		{Name: "options-json", Desc: "Optional JSON options passed through to live graph"},
	}
	return common.Shortcut{
		Service:           memoryService,
		Command:           "+live-" + action,
		Description:       "Query live graph " + action,
		Risk:              "read",
		AuthTypes:         []string{"user"},
		Scopes:            []string{memoryScope},
		ConditionalScopes: append([]string(nil), liveGraphAllDownstreamScopes...),
		HasFormat:         true,
		Flags:             append(windowFlags, flags...),
		Validate: func(_ context.Context, r *common.RuntimeContext) error {
			if _, err := liveGraphBody(action, r, time.Now()); err != nil {
				return err
			}
			_, err := liveGraphMaxPages(action, r)
			return err
		},
		DryRun: func(_ context.Context, r *common.RuntimeContext) *common.DryRunAPI {
			body, _ := liveGraphBody(action, r, time.Now())
			return common.NewDryRunAPI().POST(path).Body(body)
		},
		Execute: func(ctx context.Context, r *common.RuntimeContext) error {
			body, err := liveGraphBody(action, r, time.Now())
			if err != nil {
				return err
			}
			maxPages, err := liveGraphMaxPages(action, r)
			if err != nil {
				return err
			}
			if extraScopes := liveGraphDownstreamScopesForRequest(action, r); len(extraScopes) > 0 {
				if err := r.EnsureScopes(extraScopes); err != nil {
					return err
				}
			}
			call := func() (map[string]any, error) {
				callCtx := ctx
				cancel := func() {}
				if _, hasDeadline := ctx.Deadline(); !hasDeadline {
					callCtx, cancel = context.WithTimeout(ctx, liveGraphRequestTimeout)
				}
				defer cancel()
				resp, err := callMemoryAPITypedWithContext(r, callCtx, "POST", path, body)
				if err != nil {
					return nil, err
				}
				if data, ok := resp["data"].(map[string]any); ok {
					return data, nil
				}
				return resp, nil
			}
			page, err := call()
			if err != nil {
				return err
			}
			if action != "detail" && !r.Changed("limit") {
				page, err = collectLiveGraph(page, body, maxPages, call)
				if err != nil {
					return err
				}
			}
			r.OutFormat(page, nil, nil)
			return nil
		}}
}

var liveGraphScan = liveGraphShortcut(
	"scan",
	common.Flag{Name: "sources", Type: "string_slice", Desc: "Comma-separated sources: approval, base, calendar, doc, im, mail, meeting, sheets, task (default: all nine)"},
	common.Flag{Name: "limit", Type: "int", Desc: "Request a single page with this per-source limit (1-100)"},
	common.Flag{Name: "cursor", Desc: "Resume a scan with the same time window and page size"},
	common.Flag{Name: "max-pages", Type: "int", Default: "20", Desc: "Maximum pages to auto-collect when --limit is omitted (1-100)"},
)
var liveGraphDetail = liveGraphShortcut(
	"detail",
	common.Flag{Name: "id", Type: "string_array", Required: true, Desc: "Node or edge ID; repeat for multiple IDs"},
	common.Flag{Name: "body", Type: "bool", Desc: "Include content"},
	common.Flag{Name: "attachments", Type: "bool", Desc: "Include attachment details"},
)
var liveGraphNeighbors = liveGraphShortcut(
	"neighbors",
	common.Flag{Name: "id", Required: true, Desc: "Seed node ID"},
	common.Flag{Name: "cursor", Desc: "Resume from a neighbors cursor"},
	common.Flag{Name: "max-pages", Type: "int", Default: "20", Desc: "Maximum pages to auto-collect (1-100)"},
)

func liveGraphMaxPages(action string, r *common.RuntimeContext) (int, error) {
	if action == "detail" {
		return 1, nil
	}
	if !r.Changed("max-pages") {
		return liveGraphDefaultMaxPages, nil
	}
	v := r.Int("max-pages")
	if v < 1 || v > liveGraphMaxAllowedPages {
		return 0, common.ValidationErrorf("--max-pages must be 1 to %d", liveGraphMaxAllowedPages)
	}
	return v, nil
}

func liveGraphDownstreamScopesForRequest(action string, r *common.RuntimeContext) []string {
	switch action {
	case "scan":
		sources := r.StrSlice("sources")
		if len(sources) == 0 {
			return append([]string(nil), liveGraphAllDownstreamScopes...)
		}
		return collectScopesForSources(sources)
	case "detail":
		return collectScopesForNodeIDs(r.StrArray("id"))
	case "neighbors":
		return collectScopesForNodeIDs([]string{r.Str("id")})
	default:
		return nil
	}
}

func collectScopesForSources(sources []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, raw := range sources {
		name := strings.ToLower(strings.TrimSpace(raw))
		scopes, ok := liveGraphSourceScopes[name]
		if !ok {
			continue
		}
		for _, s := range scopes {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func collectScopesForNodeIDs(ids []string) []string {
	var sources []string
	for _, rawID := range ids {
		if src := inferLiveGraphSourceFromID(rawID); src != "" {
			sources = append(sources, src)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	return collectScopesForSources(sources)
}

func inferLiveGraphSourceFromID(id string) string {
	trimmed := strings.ToLower(strings.TrimSpace(id))
	prefix, _, ok := strings.Cut(trimmed, ":")
	if !ok {
		return ""
	}
	switch prefix {
	case "approval", "approval_instance", "approval_task":
		return "approval"
	case "base", "bitable", "base_record":
		return "base"
	case "calendar", "calendar_event":
		return "calendar"
	case "doc", "doc_day", "docx":
		return "doc"
	case "im", "im_day", "chat":
		return "im"
	case "mail", "mail_message", "mail_thread":
		return "mail"
	case "meeting", "vc":
		return "meeting"
	case "sheet", "sheets", "spreadsheet":
		return "sheets"
	case "task":
		return "task"
	default:
		return ""
	}
}

func liveGraphBody(action string, r *common.RuntimeContext, now time.Time) (map[string]any, error) {
	b := map[string]any{}
	if r.Bool("today") {
		if r.Changed("start-ms") || r.Changed("end-ms") {
			return nil, common.ValidationErrorf("--today cannot be combined with --start-ms or --end-ms")
		}
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		b["start_ms"] = start.UnixMilli()
		b["end_ms"] = start.AddDate(0, 0, 1).UnixMilli()
	} else if action == "scan" || r.Changed("start-ms") || r.Changed("end-ms") {
		start, e1 := strconv.ParseInt(r.Str("start-ms"), 10, 64)
		end, e2 := strconv.ParseInt(r.Str("end-ms"), 10, 64)
		if e1 != nil || e2 != nil || start <= 0 || end <= start {
			return nil, common.ValidationErrorf("supply --today or a valid --start-ms and --end-ms pair")
		}
		b["start_ms"] = start
		b["end_ms"] = end
	}
	switch action {
	case "scan":
		if src := r.StrSlice("sources"); len(src) > 0 {
			b["sources"] = src
		}
		if r.Changed("limit") {
			v := r.Int("limit")
			if v < 1 || v > 100 {
				return nil, common.ValidationErrorf("--limit must be 1 to 100")
			}
			b["limit"] = v
		}
	case "detail":
		b["ids"] = r.StrArray("id")
		b["body"] = r.Bool("body")
		b["attachments"] = r.Bool("attachments")
	case "neighbors":
		b["id"] = r.Str("id")
	}
	if rawOpt := strings.TrimSpace(r.Str("options-json")); rawOpt != "" {
		if action == "neighbors" {
			if !json.Valid([]byte(rawOpt)) {
				return nil, common.ValidationErrorf("--options-json must be valid JSON")
			}
			b["options_json"] = rawOpt
		} else {
			var optMap map[string]string
			if err := json.Unmarshal([]byte(rawOpt), &optMap); err != nil {
				return nil, common.ValidationErrorf("--options-json must be a JSON object mapping source names to JSON strings")
			}
			b["options_json"] = optMap
		}
	}
	if action != "detail" && r.Str("cursor") != "" {
		b["cursor"] = r.Str("cursor")
	}
	return b, nil
}

func collectLiveGraph(page, body map[string]any, maxPages int, next func() (map[string]any, error)) (map[string]any, error) {
	if maxPages < 1 {
		maxPages = 1
	}
	out := map[string]any{"has_more": false}
	statuses := map[string]any{}
	cursors := map[string]bool{}
	if initial, ok := body["cursor"].(string); ok && initial != "" {
		cursors[initial] = true
	}
	nodes, edges := []any{}, []any{}
	nodeIDs, edgeIDs := map[string]bool{}, map[string]bool{}
	pagesCollected := 0
	for {
		var err error
		nodes, err = appendLiveRecords(nodes, nodeIDs, page, "nodes", "node_id")
		if err != nil {
			return nil, err
		}
		edges, err = appendLiveRecords(edges, edgeIDs, page, "edges", "edge_id")
		if err != nil {
			return nil, err
		}
		if s, ok := page["source_status"].(map[string]any); ok {
			for k, v := range s {
				statuses[k] = v
			}
		}
		pagesCollected++
		more, ok := page["has_more"].(bool)
		if !ok {
			return nil, fmt.Errorf("live graph response is missing has_more")
		}
		if !more {
			break
		}
		cursor, _ := page["cursor"].(string)
		if cursor == "" || cursors[cursor] {
			return nil, fmt.Errorf("live graph pagination did not advance")
		}
		if pagesCollected >= maxPages {
			out["has_more"] = true
			out["cursor"] = cursor
			break
		}
		cursors[cursor] = true
		body["cursor"] = cursor
		page, err = next()
		if err != nil {
			return nil, err
		}
	}
	out["nodes"] = nodes
	out["edges"] = edges
	out["source_status"] = statuses
	return out, nil
}

func appendLiveRecords(dst []any, seen map[string]bool, page map[string]any, field, key string) ([]any, error) {
	values, ok := page[field].([]any)
	if !ok {
		return nil, fmt.Errorf("invalid %s in live graph response", field)
	}
	for _, v := range values {
		item, _ := v.(map[string]any)
		id, _ := item[key].(string)
		if id == "" {
			return nil, fmt.Errorf("missing %s in live graph response", key)
		}
		if !seen[id] {
			seen[id] = true
			dst = append(dst, item)
		}
	}
	return dst, nil
}
