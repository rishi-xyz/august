package httpx

import (
	"net/http"
	"time"
)

// Cookie returns a cookie for a __Host- prefixed name: Secure, HttpOnly,
// SameSite=Lax, Path=/ and no Domain, so subdomains cannot set or read it.
// Lax still sends it on top-level navigations back from GitHub. A negative
// maxAge deletes the cookie.
func Cookie(name, value string, maxAge time.Duration) *http.Cookie {
	c := &http.Cookie{
		Name: name, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(maxAge.Seconds()),
	}
	if maxAge < 0 {
		c.MaxAge = -1
	}
	return c
}
