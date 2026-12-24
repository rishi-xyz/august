package models

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/august-dev/august/runner/egress"
	"github.com/august-dev/august/runner/llm"
	"github.com/august-dev/august/runner/sandbox"
)

// maxReply bounds a provider's response: the longest reply August asks for
// (llm.MaxTokens) fits many times over.
const maxReply = 8 << 20

// errPrivate is a provider whose name leads to a private address.
var errPrivate = errors.New("the address is not public")

// checkAddress refuses a provider the control plane must not call.
func (s *Service) checkAddress(p *llm.Provider) error {
	if s.allowPrivate {
		return nil
	}
	if p.BaseURL.Scheme != "https" {
		return fmt.Errorf("%w: the base URL must be https and public; to use a model on your own network, run August on your own runner", llm.ErrSettings)
	}
	if err := sandbox.ValidateHost(p.BaseURL.Hostname()); err != nil {
		return fmt.Errorf("%w: the base URL must name a public host, not an IP address", llm.ErrSettings)
	}
	return nil
}

// client calls p, an address an org chose.
func (s *Service) client(p *llm.Provider) *llm.Client {
	hc := publicClient
	if s.allowPrivate {
		hc = anyClient
	}
	return llm.NewClient(p, option.WithHTTPClient(hc))
}

var (
	publicClient = newHTTPClient(dialPublic)
	anyClient    = newHTTPClient(nil)
)

// newHTTPClient is a client for servers August does not trust. control, when
// set, may refuse each address about to be dialed.
//
// SECURITY: it ignores proxy settings, follows no redirect (which could lead
// inside, or carry the request elsewhere) and reads at most maxReply.
func newHTTPClient(control func(network, address string, c syscall.RawConn) error) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: control}
	return &http.Client{
		Transport: capped{&http.Transport{
			DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: time.Minute, MaxIdleConns: 100,
			ForceAttemptHTTP2: true,
		}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// dialPublic allows public addresses only. It sees the address after the
// name is resolved, so a name that changes between checks gains nothing.
func dialPublic(_, address string, _ syscall.RawConn) error {
	a, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("dial %q: %w", address, err)
	}
	if !egress.PublicIP(a.Addr()) {
		return errPrivate
	}
	return nil
}

// capped fails a response body that is longer than maxReply.
type capped struct{ next http.RoundTripper }

// RoundTrip sends r and caps the response's body.
func (c capped) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := c.next.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	resp.Body = struct {
		io.Reader
		io.Closer
	}{http.MaxBytesReader(nil, resp.Body, maxReply), resp.Body}
	return resp, nil
}
