// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memorypre

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/spf13/pflag"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/client"
)

// The zero value means self. An explicit, invalid selector must never become self.
type Target struct {
	OpenID string
	query  string
	byName bool
}

func ParseTarget(flags *pflag.FlagSet) (Target, error) {
	if flags.Changed("user_name") {
		if flags.Changed("user") {
			return Target{}, errs.NewValidationError(errs.SubtypeInvalidArgument, "--user_name and --user are mutually exclusive").WithParam("--user_name")
		}
		raw, _ := flags.GetString("user_name")
		name := strings.TrimSpace(raw)
		if name == "" || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
			return Target{}, errs.NewValidationError(errs.SubtypeInvalidArgument, "provide a nonempty name without control characters").WithParam("--user_name")
		}
		return Target{query: name, byName: true}, nil
	}
	if flags.Changed("user") {
		user, _ := flags.GetString("user")
		switch {
		case ValidOpenID(user):
			return Target{OpenID: user}, nil
		case ValidEmail(user):
			return Target{query: user}, nil
		default:
			return Target{}, errs.NewValidationError(errs.SubtypeInvalidArgument, "expected an application OpenID (ou_...) or a single email address").WithParam("--user")
		}
	}
	return Target{}, nil
}

func (t Target) IsSelf() bool { return t == (Target{}) }

func (t Target) NeedsLookup() bool { return t.query != "" }

func (t Target) SearchBody() map[string]any {
	return map[string]any{"query": t.query, "filter": map[string]bool{"exclude_outer_contact": true}}
}

// Resolve once with the same PRE client as the data request. Never reuse a
// search result's position across calls, since directory rankings can change.
func (t Target) Resolve(ctx context.Context, api *client.APIClient, command string) (string, error) {
	if t.query == "" {
		return t.OpenID, nil
	}
	data, id, err := Post[contactResults](ctx, api, command, client.RawApiRequest{
		URL: ContactPath, Params: map[string]any{"page_size": 30}, Data: t.SearchBody(),
	})
	if err != nil {
		return "", err
	}
	if t.byName {
		return data.resolveName(t.query, id)
	}
	return data.resolveEmail(t.query, id)
}

type candidate struct {
	Name       string `json:"name"`
	Department string `json:"department,omitempty"`
	Email      string `json:"email,omitempty"`
	OpenID     string `json:"open_id"`
}

// Extend the CLI confirmation envelope without mixing directory results into
// stdout or prompting on stdin (agents often run with neither a TTY nor stdin).
type selectionRequired struct {
	*errs.ConfirmationRequiredError
	Candidates []candidate `json:"candidates"`
	HasMore    bool        `json:"has_more"`
}

func (e *selectionRequired) Unwrap() error { return e.ConfirmationRequiredError }

func (data *contactResults) resolveName(name, id string) (string, error) {
	fail := func(msg string) error {
		return errs.NewValidationError(errs.SubtypeFailedPrecondition, "%s", msg).
			WithParam("--user_name").WithLogID(id).WithHint("check the full name and its visibility to the current application")
	}
	if data.HasMore == nil {
		return "", fail("contact search did not report whether the results are complete")
	}
	seen := make(map[string]bool)
	var candidates []candidate
	for _, u := range data.Items {
		m := u.Meta
		if m.CrossTenant == nil || *m.CrossTenant || !ValidOpenID(u.ID) || seen[u.ID] {
			continue
		}
		seen[u.ID] = true
		display := cmp.Or(m.Names["zh_cn"], m.Names["en_us"])
		for _, lang := range slices.Sorted(maps.Keys(m.Names)) {
			v := strings.TrimSpace(m.Names[lang])
			if strings.EqualFold(v, name) {
				// A single fuzzy hit, one exact among several, or an incomplete
				// page still requires an explicit choice.
				if len(data.Items) == 1 && !*data.HasMore {
					return u.ID, nil
				}
				display = v
				break
			}
			display = cmp.Or(display, v)
		}
		// As in contact +search-user, only the second line describes the department.
		_, rest, _ := strings.Cut(u.DisplayInfo, "\n")
		department, _, _ := strings.Cut(rest, "\n")
		candidates = append(candidates, candidate{
			Name: display, Department: strings.TrimSpace(department),
			Email: cmp.Or(m.Enterprise, m.Email), OpenID: u.ID,
		})
	}
	if len(candidates) == 0 {
		return "", fail("no verified same-tenant candidate for this name on the returned page")
	}
	return "", &selectionRequired{
		ConfirmationRequiredError: errs.NewConfirmationRequiredError(errs.RiskRead, "select_user", "confirm the intended user before continuing").
			WithLogID(id).WithHint("ask the user to choose a candidate, then replace --user_name with --user <open_id> using the same profile, or refine the name"),
		Candidates: candidates, HasMore: *data.HasMore,
	}
}
