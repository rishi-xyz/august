package github

import (
	"context"
	"net/http"
)

// User is a GitHub account's public profile.
type User struct {
	ID        int64  `json:"id"`
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

// Email is one address on the signed-in account.
type Email struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

// User returns the account a user access token belongs to.
func (c *Client) User(ctx context.Context, token string) (User, error) {
	var u User
	err := c.do(ctx, http.MethodGet, token, "/user", nil, &u)
	return u, err
}

// Emails returns the account's addresses. For a GitHub App it needs the
// "Email addresses: read" account permission; for an OAuth app, user:email.
func (c *Client) Emails(ctx context.Context, token string) ([]Email, error) {
	var e []Email
	err := c.do(ctx, http.MethodGet, token, "/user/emails", nil, &e)
	return e, err
}

// UserInstallationIDs lists the IDs of this App's installations that the
// user behind token can access. Use it to prove a user controls an
// installation before trusting an installation_id from a browser.
func (c *Client) UserInstallationIDs(ctx context.Context, token string) ([]int64, error) {
	items, err := list[struct {
		ID int64 `json:"id"`
	}](ctx, c, token, "/user/installations", "installations")
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	return ids, nil
}
