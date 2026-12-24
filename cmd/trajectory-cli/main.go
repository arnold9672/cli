// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"code.byted.org/lark_search/larksuite-cli/errs"
	_ "code.byted.org/lark_search/larksuite-cli/extension/credential/env"
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/internal/memorypre"
	"code.byted.org/lark_search/larksuite-cli/internal/output"
	"code.byted.org/lark_search/larksuite-cli/internal/validate"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := command(os.Stdout, os.Stderr, func(profile string) *cmdutil.Factory {
		return cmdutil.NewDefault(nil, cmdutil.InvocationContext{Profile: profile})
	}).ExecuteContext(ctx)
	stop()
	if err != nil {
		if _, ok := errs.ProblemOf(err); !ok {
			err = errs.NewInternalError(errs.SubtypeUnknown, "trajectory command failed").WithCause(err)
		}
		output.WriteTypedErrorEnvelope(os.Stderr, err, "user")
		os.Exit(output.ExitCodeOf(err))
	}
}

type request struct {
	Mode     string   `json:"mode"`
	Start    int64    `json:"start_time_ms"`
	End      int64    `json:"end_time_ms"`
	Sources  []string `json:"sources"`
	Actions  []string `json:"actions,omitempty"`
	Entities []string `json:"entity_types,omitempty"`
	Size     int      `json:"page_size"`
	Content  bool     `json:"pack_content"`
	Page     string   `json:"page_token,omitempty"`
	Detail   string   `json:"content_page_token,omitempty"`
	Target   string   `json:"target_user_id,omitempty"`
}

func invalid(name, msg string) error {
	return errs.NewValidationError(errs.SubtypeInvalidArgument, "%s", msg).WithParam(name)
}

func timestamp(value, flag string) (int64, error) {
	if n, err := strconv.ParseInt(value, 10, 64); err == nil && len(value) == 13 && n > 0 {
		return n, nil
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil && t.UnixMilli() > 0 {
		return t.UnixMilli(), nil
	}
	return 0, invalid(flag, "expected RFC3339 with timezone or a 13-digit Unix millisecond timestamp")
}

func command(out, stderr io.Writer, factory func(string) *cmdutil.Factory) *cobra.Command {
	var profile string
	root := &cobra.Command{Use: "trajectory-cli", Short: "Query or export user trajectories in PRE / " + lane, SilenceErrors: true, SilenceUsage: true, DisableSuggestions: true}
	root.SetOut(out)
	root.SetErr(stderr)
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetFlagErrorFunc(func(_ *cobra.Command, e error) error { return invalid("flags", e.Error()) })
	root.PersistentFlags().StringVar(&profile, "profile", "", "lark-cli profile (user access, memory:hub)")
	for _, mode := range []string{"query", "download"} {
		r := request{Mode: mode}
		var start, end, dir, user string
		var dry bool
		c := &cobra.Command{Use: mode, Short: "Return one page of your own trajectory as JSON", Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return invalid("args", "unexpected positional arguments")
			}
			return nil
		}}
		f := c.Flags()
		f.StringVar(&start, "start", "", "inclusive start, RFC3339 or milliseconds (required)")
		f.StringVar(&end, "end", "", "exclusive end, RFC3339 or milliseconds (required, sequential windows of up to 7 days)")
		f.StringSliceVar(&r.Sources, "sources", nil, "comma-separated im,doc,vc (required for download)")
		f.StringSliceVar(&r.Entities, "entity-types", nil, "comma-separated entity types")
		f.StringSliceVar(&r.Actions, "actions", nil, "comma-separated actions")
		f.IntVar(&r.Size, "page-size", 20, "items per page (1-100)")
		f.BoolVar(&r.Content, "content", false, "request authorized text content")
		f.BoolVar(&dry, "dry-run", false, "print the initial request without credentials, network or filesystem writes")
		if mode == "query" {
			f.StringVar(&r.Page, "page-token", "", "next list page token")
			f.StringVar(&r.Detail, "content-page-token", "", "next content token (requires --content)")
		} else {
			c.Short = "Export all pages to a new private directory"
			f.StringVar(&dir, "output", "", "new directory under the working directory (required)")
			f.StringVar(&user, "user", "", "same-tenant OpenID or email (email lookup needs contact:user:search; default: self)")
		}
		c.RunE = func(cmd *cobra.Command, _ []string) error {
			var err error
			if r.Start, err = timestamp(start, "--start"); err != nil {
				return err
			}
			if r.End, err = timestamp(end, "--end"); err != nil {
				return err
			}
			if r.End <= r.Start {
				return invalid("--end", "end must be later than start")
			}
			if r.Size < 1 || r.Size > 100 {
				return invalid("--page-size", "expected 1-100")
			}
			if len(r.Sources) == 0 {
				if mode == "download" || f.Changed("sources") {
					return invalid("--sources", "specify at least one source")
				}
				r.Sources = []string{"im", "doc", "vc"}
			}
			seen := map[string]bool{}
			for _, s := range r.Sources {
				if (s != "im" && s != "doc" && s != "vc") || seen[s] {
					return invalid("--sources", "use each of im,doc,vc at most once")
				}
				seen[s] = true
			}
			for k, values := range map[string][]string{"actions": r.Actions, "entity-types": r.Entities} {
				if len(values) > 32 {
					return invalid("--"+k, "at most 32 filters")
				}
				for _, v := range values {
					if strings.TrimSpace(v) == "" || len(v) > 64 {
						return invalid("--"+k, "expected 1-64 bytes per filter")
					}
				}
			}
			var email string
			if mode == "download" {
				if f.Changed("user") {
					switch {
					case memorypre.ValidOpenID(user):
						r.Target = user
					case memorypre.ValidEmail(user):
						email = user
					default:
						return invalid("--user", "expected an application OpenID (ou_...) or a single email address")
					}
				}
				if strings.TrimSpace(dir) == "" {
					return invalid("--output", "specify a new output directory")
				}
				if dir, err = validate.SafeOutputPath(dir); err != nil {
					return invalid("--output", "use a safe path under the working directory")
				}
			} else {
				if f.Changed("page-token") && strings.TrimSpace(r.Page) == "" {
					return invalid("--page-token", "empty list token")
				}
				if f.Changed("content-page-token") && (strings.TrimSpace(r.Detail) == "" || r.Page != "" || !r.Content) {
					return invalid("--content-page-token", "use a nonempty token with --content and without --page-token")
				}
			}
			first, err := firstWindow(r)
			if err != nil {
				return err
			}
			if dry {
				if email != "" {
					first.Target = "<resolved_open_id>"
				}
				preview := map[string]any{"method": "POST", "url": baseURL + path, "headers": memorypre.Headers(), "body": first}
				if email != "" {
					preview["target_lookup"] = map[string]string{"method": "POST", "url": baseURL + contactPath, "scope": "contact:user:search"}
				}
				if r.End-r.Start > windowMS {
					preview["window_count"] = 1 + (r.End-r.Start-1)/windowMS
				}
				return emit(out, preview)
			}
			api, err := memorypre.NewClient(cmd.Context(), factory(profile), path)
			if err != nil {
				return err
			}
			if email != "" {
				r.Target, err = memorypre.ResolveEmail(cmd.Context(), api, email, "trajectory-cli download")
				if err != nil {
					return err
				}
			}
			call := trajectoryCaller(api)
			if mode == "download" {
				return export(cmd.Context(), call, r, dir, out)
			}
			data, err := queryPage(cmd.Context(), call, r, first)
			if err != nil {
				return err
			}
			return emit(out, data)
		}
		root.AddCommand(c)
	}
	return root
}

func emit(out io.Writer, data any) error {
	if err := json.NewEncoder(out).Encode(map[string]any{"ok": true, "identity": "user", "data": data}); err != nil {
		return fileErr(err)
	}
	return nil
}
