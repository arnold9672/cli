// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"net/mail"
	"strings"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/client"
)

const contactPath = "/open-apis/contact/v3/users/search"

func validEmail(value string) bool {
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

// Search can return fuzzy matches. Only an exact, unambiguous address in the
// caller's tenant may become the target. The server still checks access.
func resolveEmail(ctx context.Context, api *client.APIClient, email string) (string, error) {
	data, id, err := postPRE[contactResults](ctx, api, "download", client.RawApiRequest{
		URL: contactPath, Params: map[string]any{"page_size": 30},
		Data: map[string]any{"query": email, "filter": map[string]bool{"exclude_outer_contact": true}},
	})
	if err != nil {
		return "", err
	}
	fail := func(msg string) error {
		return errs.NewValidationError(errs.SubtypeFailedPrecondition, "%s", msg).WithParam("--user").WithLogID(id).WithHint("check the email or pass the target OpenID from the same application")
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
		if m.CrossTenant == nil || *m.CrossTenant || !openID.MatchString(u.ID) {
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
