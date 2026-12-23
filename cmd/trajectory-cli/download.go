// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/vfs"
)

type coverageGap struct {
	Source string `json:"source"`
	Action string `json:"action,omitempty"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	LogID  string `json:"log_id,omitempty"`
}

type manifest struct {
	Pages        int               `json:"pages"`
	Count        int               `json:"count"`
	Finished     bool              `json:"pagination_finished"`
	SourceStates map[string]string `json:"source_states"`
	Coverage     string            `json:"coverage"`
	FirstGap     *coverageGap      `json:"first_coverage_gap,omitempty"`
	ContentGaps  int               `json:"content_gaps"`
	File         string            `json:"file"`
	LastLogID    string            `json:"last_log_id,omitempty"`
}

func fileErr(err error) error {
	return errs.NewInternalError(errs.SubtypeFileIO, "cannot write trajectory output: %v", err).WithCause(err)
}

func export(ctx context.Context, call caller, r request, dir string, out io.Writer) error {
	if _, err := vfs.Lstat(dir); err == nil {
		return invalid("--output", "output directory already exists")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fileErr(err)
	}
	if err := vfs.MkdirAll(dir, 0700); err != nil {
		return fileErr(err)
	}
	partial := filepath.Join(dir, "items.partial.jsonl")
	f, err := vfs.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fileErr(err)
	}
	m := manifest{File: "items.partial.jsonl", Coverage: "unknown", SourceStates: map[string]string{}}
	for _, s := range r.Sources {
		m.SourceStates[s] = "unknown"
	}
	fetchErr := m.collect(ctx, call, r, json.NewEncoder(f))
	if problem, ok := errs.ProblemOf(fetchErr); ok && problem.LogID != "" {
		m.LastLogID = problem.LogID
	}
	if err := f.Close(); err != nil {
		return fileErr(err)
	}
	if fetchErr == nil {
		m.File = "items.jsonl"
		if err := vfs.Rename(partial, filepath.Join(dir, m.File)); err != nil {
			return fileErr(err)
		}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fileErr(err)
	}
	if err := vfs.WriteFile(filepath.Join(dir, "manifest.json"), data, 0600); err != nil {
		return fileErr(err)
	}
	if fetchErr != nil {
		return fetchErr
	}
	return emit(out, m)
}

func gap(state string) bool {
	switch state {
	case "success", "ready", "no_records", "complete", "covered", "unknown", "":
		return false
	}
	return true
}

func (m *manifest) collect(ctx context.Context, call caller, full request, enc *json.Encoder) error {
	r := window(full, full.Start)
	seen := map[string]bool{}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p, err := call(ctx, r)
		if err != nil {
			return err
		}
		if p.Token != "" && seen[p.Token] {
			return badPage(p.LogID)
		}
		m.Pages++
		m.LastLogID = p.LogID
		for _, s := range p.Statuses {
			if !gap(m.SourceStates[s.Source]) {
				m.SourceStates[s.Source] = s.State
			}
			if gap(s.State) && m.FirstGap == nil {
				m.FirstGap = &coverageGap{Source: s.Source, State: s.State, Reason: s.Reason, LogID: p.LogID}
			}
		}
		for _, c := range p.Coverage {
			if state := str(c, "state"); gap(state) && m.FirstGap == nil {
				m.FirstGap = &coverageGap{Source: str(c, "source"), Action: str(c, "action"), State: state, Reason: str(c, "reason"), LogID: p.LogID}
			}
		}
		if m.FirstGap != nil {
			m.Coverage = "partial"
		}
		for _, item := range p.Items {
			if err := completeItem(ctx, call, r, item); err != nil {
				return err
			}
			if r.Content && str(item, "pack_status") != "success" {
				m.ContentGaps++
			}
			if err := enc.Encode(item); err != nil {
				return fileErr(err)
			}
			m.Count++
		}
		if !*p.More {
			if r.End == full.End {
				break
			}
			r = window(full, r.End)
			clear(seen)
			continue
		}
		seen[p.Token] = true
		r.Page = p.Token
	}
	m.Finished = true
	if m.Coverage == "partial" || m.ContentGaps > 0 {
		return errs.NewValidationError(errs.SubtypeFailedPrecondition, "incomplete trajectory export").WithLogID(m.LastLogID).WithHint("inspect first_coverage_gap and content_gaps in manifest.json and review items.partial.jsonl")
	}
	return nil
}

// Detail cursors are scoped to one item and must never replace the list cursor.
func completeItem(ctx context.Context, call caller, r request, item map[string]any) error {
	r.Page = ""
	seen := map[string]bool{}
	for token := str(item, "content_page_token"); token != ""; {
		if !r.Content || seen[token] {
			return badPage("")
		}
		seen[token] = true
		r.Detail = token
		p, err := call(ctx, r)
		if err != nil {
			return err
		}
		if *p.More || len(p.Items) != 1 || str(p.Items[0], "trajectory_id") != str(item, "trajectory_id") {
			return badPage(p.LogID)
		}
		next := p.Items[0]
		prior, _ := item["contents"].([]any)
		more, _ := next["contents"].([]any)
		item["contents"] = append(prior, more...)
		token = str(next, "content_page_token")
		item["pack_status"] = next["pack_status"]
		delete(item, "pack_reason")
		if reason := str(next, "pack_reason"); reason != "" {
			item["pack_reason"] = reason
		}
	}
	delete(item, "content_page_token")
	return nil
}
