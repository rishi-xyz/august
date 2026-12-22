package redact

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// Sandbox returns sb with container logs and command output redacted. Files
// copied out are the caller's to redact (Bytes, Dir): only it knows whether
// they are text or an image archive of gigabytes.
func (r *Redactor) Sandbox(sb sandbox.Sandbox) sandbox.Sandbox {
	if !r.Active() {
		return sb
	}
	return redacted{Sandbox: sb, r: r}
}

type redacted struct {
	sandbox.Sandbox
	r *Redactor
}

// Logs implements sandbox.Sandbox; it returns the end of the log, as much
// as result.ReadTail keeps.
func (s redacted) Logs(ctx context.Context, c sandbox.Container) (io.ReadCloser, error) {
	rc, err := s.Sandbox.Logs(ctx, c)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.NopCloser(strings.NewReader(s.r.String(result.ReadTail(rc)))), nil
}

// Exec implements sandbox.Sandbox.
func (s redacted) Exec(ctx context.Context, c sandbox.Container, e sandbox.ExecSpec) (sandbox.ExecResult, error) {
	var flush []*lineWriter
	wrap := func(w io.Writer) io.Writer {
		if w == nil {
			return nil
		}
		lw := &lineWriter{r: s.r, w: w}
		flush = append(flush, lw)
		return lw
	}
	e.Stdout, e.Stderr = wrap(e.Stdout), wrap(e.Stderr)
	res, err := s.Sandbox.Exec(ctx, c, e)
	for _, w := range flush {
		err = errors.Join(err, w.flush())
	}
	return res, err
}

// Finding redacts a finding's text: a last check for what a scanner quotes
// from the app. Its fingerprint and enums stay as they are.
func (r *Redactor) Finding(f *client.NewFinding) {
	if !r.Active() {
		return
	}
	texts := []*string{&f.Title, f.Detail, f.SuggestedFix}
	if f.Location != nil {
		texts = append(texts, f.Location.File, f.Location.Url)
	}
	if f.ReproSteps != nil {
		for i := range *f.ReproSteps {
			texts = append(texts, &(*f.ReproSteps)[i])
		}
	}
	for _, t := range texts {
		if t != nil {
			*t = r.String(*t)
		}
	}
}

// maxLine is how much of a line without an end is held back.
const maxLine = 1 << 20

// lineWriter redacts whole lines, so a secret split between two writes is
// still found.
type lineWriter struct {
	r   *Redactor
	w   io.Writer
	buf []byte
}

// Write implements io.Writer.
func (l *lineWriter) Write(p []byte) (int, error) {
	l.buf = append(l.buf, p...)
	n := bytes.LastIndexByte(l.buf, '\n') + 1
	if n == 0 && len(l.buf) > maxLine {
		n = len(l.buf)
	}
	if n > 0 {
		if err := l.emit(n); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func (l *lineWriter) emit(n int) error {
	_, err := io.WriteString(l.w, l.r.String(string(l.buf[:n])))
	l.buf = append(l.buf[:0], l.buf[n:]...)
	return err
}

func (l *lineWriter) flush() error {
	if len(l.buf) == 0 {
		return nil
	}
	return l.emit(len(l.buf))
}
