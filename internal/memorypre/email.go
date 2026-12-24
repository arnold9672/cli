// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memorypre

import (
	"context"
	"net/mail"
	"regexp"
	"strings"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/client"
)

const ContactPath = "/open-apis/contact/v3/users/search"

var openID = regexp.MustCompile(`^ou_[A-Za-z0-9_-]+$`)

func ValidOpenID(s string) bool { return openID.MatchString(s) }

func ValidEmail(value string) bool {
	addr, err := mail.ParseAddress(value)
	return err == nil && addr.Address == value && addr.Name == ""
}

type contactResults struct {
	Items []struct {
		ID   string `json:"id"`
		Meta struct {
			Email       string `json:"mail_address"`
			Enterprise  string `json:"enterprise_mail_address"`
			CrossTenant *bool  `json:"is_cross_tenant"`
		} `json:"meta_data"`
	} `json:"items"`
	HasMore *bool `json:"has_more"`
}

func EmailSearchBody(email string) map[string]any {
	return map[string]any{"query": email, "filter": map[string]bool{"exclude_outer_contact": true}}
}

// Search can return fuzzy matches. Only an exact, unambiguous address in the
// caller's tenant may become the target. The server still checks access.
func ResolveEmail(ctx context.Context, api *client.APIClient, email, command string) (string, error) {
	data, id, err := Post[contactResults](ctx, api, command, client.RawApiRequest{
		URL: ContactPath, Params: map[string]any{"page_size": 30},
		Data: EmailSearchBody(email),
	})
	if err != nil {
		return "", err
	}
	fail := func(msg string) error {
		return errs.NewValidationError(errs.SubtypeFailedPrecondition, "%s", msg).WithParam("--user").WithLogID(id).WithHint("check the exact email address and its visibility to the current application")
	}
	if data.HasMore == nil || *data.HasMore {
		return "", fail("contact search is incomplete; cannot verify a unique match")
	}
	var target string
	for _, u := range data.Items {
		m := u.Meta
		if !strings.EqualFold(m.Email, email) && !strings.EqualFold(m.Enterprise, email) {
			continue
		}
		if m.CrossTenant == nil || *m.CrossTenant || !ValidOpenID(u.ID) {
			return "", fail("cannot verify a same-tenant OpenID for this address")
		}
		if target != "" && target != u.ID {
			return "", fail("multiple users match this email")
		}
		target = u.ID
	}
	if target == "" {
		return "", fail("no exact email match visible to this application")
	}
	return target, nil
}
