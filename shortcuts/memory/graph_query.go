// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/client"
	"code.byted.org/lark_search/larksuite-cli/internal/memorypre"
	"code.byted.org/lark_search/larksuite-cli/shortcuts/common"
)

const graphQueryPath = memoryAPIBasePath + "/graph_query"

// MemoryGraphRange queries an explicit graph time range in one request per
// 24-hour window. The underlying OpenAPI remains GraphQuery.
var MemoryGraphRange = common.Shortcut{
	Service:     memoryService,
	Command:     "+graph-range",
	Description: "Query Memory Graph data within an explicit time range",
	Risk:        "read",
	Scopes:      []string{memoryScope},
	AuthTypes:   []string{"user"},
	Tips:        []string{"Graph Detail contains Markdown body and source references; --format controls only CLI output."},
	Flags: []common.Flag{
		{Name: "start-time-sec", Desc: "inclusive Unix-second start", Required: true},
		{Name: "end-time-sec", Desc: "exclusive Unix-second end", Required: true},
		{Name: "user", Desc: "same-tenant email or current-app OpenID for an authorized PRE query (default: yourself)"},
		{Name: "user_name", Desc: "same-tenant name (contact:user:search); confirm ambiguous matches with --user <open_id>"},
	},
	Preflight: validateGraphQueryRawFlags,
	Validate: func(ctx context.Context, rctx *common.RuntimeContext) error {
		spec, err := validateGraphQueryInput(
			rctx.Str("start-time-sec"),
			rctx.Str("end-time-sec"),
			rctx.JqExpr,
			rctx.Format,
		)
		if err != nil {
			return err
		}
		_, err = bindCurrentGraphUser(spec, rctx)
		return err
	},
	DryRun: func(ctx context.Context, rctx *common.RuntimeContext) *common.DryRunAPI {
		spec, err := graphQuerySpecFromRuntime(rctx)
		if err != nil {
			// Validate runs before DryRun. Keep this defensive branch non-panicking
			// for direct hook callers if that framework invariant ever changes.
			return common.NewDryRunAPI()
		}
		spec, err = bindCurrentGraphUser(spec, rctx)
		if err != nil {
			return common.NewDryRunAPI()
		}

		dryRun := common.NewDryRunAPI()
		path := graphQueryPath
		target, err := memorypre.ParseTarget(rctx.Cmd.Flags())
		if err != nil {
			return common.NewDryRunAPI()
		}
		if !target.IsSelf() {
			dryRun.Set("headers", memorypre.Headers())
			path = memorypre.BaseURL + graphQueryPath
			spec.UserID = target.OpenID
			if target.NeedsLookup() {
				dryRun.POST(memorypre.BaseURL + memorypre.ContactPath).
					Params(map[string]any{"page_size": 30}).
					Body(target.SearchBody()).
					Desc("Resolve the same-tenant target once before querying")
				spec.UserID = "<resolved_open_id>"
			}
		}
		for _, window := range spec.Windows {
			dryRun.POST(path).
				Desc(fmt.Sprintf("Query Memory Graph data for window %d", window.Index)).
				Body(buildGraphQueryBody(spec, window))
		}
		return dryRun
	},
	Execute: func(ctx context.Context, rctx *common.RuntimeContext) error {
		spec, err := graphQuerySpecFromRuntime(rctx)
		if err != nil {
			return err
		}
		spec, err = bindCurrentGraphUser(spec, rctx)
		if err != nil {
			return err
		}
		target, err := memorypre.ParseTarget(rctx.Cmd.Flags())
		if err != nil {
			return err
		}
		if !target.IsSelf() {
			return executeGraphQueryForTarget(ctx, rctx, spec, target)
		}
		return executeGraphQuery(rctx, spec, func(callCtx context.Context, body map[string]any) (map[string]any, error) {
			return callMemoryAPITypedWithContext(rctx, callCtx, http.MethodPost, graphQueryPath, body)
		})
	},
}

func validateGraphQueryRawFlags(_ context.Context, cmd *cobra.Command) error {
	if _, err := memorypre.ParseTarget(cmd.Flags()); err != nil {
		return err
	}
	startTimeSec, _ := cmd.Flags().GetString("start-time-sec")
	endTimeSec, _ := cmd.Flags().GetString("end-time-sec")
	jqExpr, _ := cmd.Flags().GetString("jq")
	format, _ := cmd.Flags().GetString("format")
	_, err := validateGraphQueryInput(startTimeSec, endTimeSec, jqExpr, format)
	return err
}

func validateGraphQueryInput(startTimeSec, endTimeSec, jqExpr, format string) (graphQuerySpec, error) {
	spec, err := parseGraphQuerySpec(startTimeSec, endTimeSec)
	if err != nil {
		return graphQuerySpec{}, err
	}
	if jqExpr != "" {
		return graphQuerySpec{}, errs.NewValidationError(errs.SubtypeInvalidArgument, "--jq is not supported for memory +graph-range").
			WithParam("--jq")
	}
	switch format {
	case "json", "ndjson", "pretty":
		return spec, nil
	default:
		return graphQuerySpec{}, errs.NewValidationError(errs.SubtypeInvalidArgument, "--format must be json, ndjson, or pretty for memory +graph-range").
			WithParam("--format")
	}
}

func buildGraphQueryBody(spec graphQuerySpec, window graphTimeWindow) map[string]interface{} {
	return map[string]interface{}{
		"user_id": spec.UserID,
		"time_range": map[string]interface{}{
			"start_time_sec": window.StartTimeSec,
			"end_time_sec":   window.EndTimeSec,
		},
	}
}

func graphQuerySpecFromRuntime(rctx *common.RuntimeContext) (graphQuerySpec, error) {
	return parseGraphQuerySpec(rctx.Str("start-time-sec"), rctx.Str("end-time-sec"))
}

func executeGraphQueryForTarget(ctx context.Context, rctx *common.RuntimeContext, spec graphQuerySpec, target memorypre.Target) error {
	if target.NeedsLookup() {
		if err := rctx.EnsureScopes([]string{"contact:user:search"}); err != nil {
			return err
		}
	}
	api, err := memorypre.NewClient(ctx, rctx.Factory, graphQueryPath)
	if err != nil {
		return err
	}
	const command = "lark-memory-cli memory +graph-range"
	spec.UserID, err = target.Resolve(ctx, api, command)
	if err != nil {
		return err
	}
	return executeGraphQuery(rctx, spec, func(callCtx context.Context, body map[string]any) (map[string]any, error) {
		data, _, err := memorypre.Post[map[string]any](callCtx, api, command, client.RawApiRequest{URL: graphQueryPath, Data: body})
		if err != nil {
			return nil, err
		}
		return *data, nil
	})
}

func executeGraphQuery(rctx *common.RuntimeContext, spec graphQuerySpec, post func(context.Context, map[string]any) (map[string]any, error)) error {
	call := func(callCtx context.Context, window graphTimeWindow) (map[string]interface{}, error) {
		return post(client.WithSingleTransportAttempt(callCtx), buildGraphQueryBody(spec, window))
	}
	emit := func(out graphWindowResult) error {
		var renderErr error
		if err := rctx.OutStream(out, func(w io.Writer) {
			renderErr = renderGraphWindowPretty(w, out)
		}); err != nil {
			return err
		}
		return renderErr
	}
	return runGraphQueryWindows(rctx.Ctx(), spec.Windows, call, emit, graphQueryRetryInterval)
}

func annotateGraphWindowError(err error, window graphTimeWindow, attempts int) error {
	suffix := fmt.Sprintf(
		"failed window: window_index=%d start_time_sec=%d end_time_sec=%d attempts=%d",
		window.Index,
		window.StartTimeSec,
		window.EndTimeSec,
		attempts,
	)
	if problem, ok := errs.ProblemOf(err); ok {
		problem.Message = "graph query request failed"
		problem.Hint = suffix
		var authErr *errs.AuthenticationError
		if errors.As(err, &authErr) {
			authErr.UserOpenID = ""
		}
		return err
	}
	return errs.NewInternalError(errs.SubtypeUnknown, "graph query window failed").
		WithHint("%s", suffix).
		WithCause(err)
}
