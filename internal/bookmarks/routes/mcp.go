// SPDX-License-Identifier: AGPL-3.0-only

package routes

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/doug-martin/goqu/v9"

	"codeberg.org/readeck/readeck/internal/auth"
	"codeberg.org/readeck/readeck/internal/auth/users"
	"codeberg.org/readeck/readeck/pkg/forms"
)

// SaveMCPBookmark reuses the normal create form without forwarding client
// headers, cookies or arbitrary form fields to Readeck's API.
func SaveMCPBookmark(ctx context.Context, uid, link, title string, labels []string) (string, error) {
	u, err := users.Users.GetOne(goqu.C("uid").Eq(uid))
	if err != nil || !u.HasPermission("api:bookmarks", "write") {
		return "", errors.New("Readeck account unavailable or missing write permission")
	}
	ctx = auth.WithAuthInfo(ctx, &auth.Info{User: u})
	f := forms.New[createForm](ctx)
	forms.BindValues(url.Values{"url": {link}, "title": {title}, "labels": labels}, f)
	if !f.IsValid() {
		return "", errors.New("invalid article details")
	}
	b, err := f.createBookmark((&http.Request{}).WithContext(ctx))
	if err != nil {
		return "", errors.New("could not confirm save; check Readeck before retrying")
	}
	return b.UID, nil
}
