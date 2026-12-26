// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package chatgptauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

func (s Store) ActiveBinding(ctx context.Context) (string, error) {
	var binding string
	err := s.withLock(ctx, func() error {
		a, err := s.Selected("")
		if err != nil {
			return err
		}
		if a.AccessToken == "" || !a.PlanEnabled() || (a.PendingRefresh != nil && a.PendingRefresh.IdentityError != "") {
			return errors.New("active ChatGPT registration requires sign-in with plan usage")
		}
		binding, err = s.bindingLocked(a)
		return err
	})
	return binding, err
}

// The existing host UUID scopes the label to this installation. It is a
// namespace, not a secret. Neither the label nor its digest authorizes access.
func (s Store) bindingLocked(a *Auth) (string, error) {
	host, err := s.hostLocked()
	if err != nil {
		return "", err
	}
	identity, _ := json.Marshal([5]string{"ocr.chatgpt-registration/v1", host, a.Issuer, a.ClientID, a.Subject})
	sum := sha256.Sum256(identity)
	return hex.EncodeToString(sum[:]), nil
}
