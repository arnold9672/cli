// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memorypre

import (
	"net/mail"
	"regexp"
	"strings"

	"code.byted.org/lark_search/larksuite-cli/errs"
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
		ID          string `json:"id"`
		DisplayInfo string `json:"display_info"`
		Meta        struct {
			Names       map[string]string `json:"i18n_names"`
			Email       string            `json:"mail_address"`
			Enterprise  string            `json:"enterprise_mail_address"`
			CrossTenant *bool             `json:"is_cross_tenant"`
		} `json:"meta_data"`
	} `json:"items"`
	HasMore *bool `json:"has_more"`
}

// Search can return fuzzy matches. Only an exact, unambiguous address in the
// caller's tenant may become the target. The server still checks access.
func (data *contactResults) resolveEmail(email, id string) (string, error) {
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
