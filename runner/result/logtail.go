package result

import "io"

// MaxLogBytes bounds the log a step keeps in memory for its blocker.
const MaxLogBytes = 4 << 20

// LogTail is an io.Writer that keeps about the last Max bytes written to
// it: a failure is at the end of a log. The zero value keeps MaxLogBytes.
type LogTail struct {
	Max int
	buf []byte
}

func (l *LogTail) limit() int {
	if l.Max > 0 {
		return l.Max
	}
	return MaxLogBytes
}

// Write implements io.Writer; it never fails.
func (l *LogTail) Write(p []byte) (int, error) {
	l.buf = append(l.buf, p...)
	if n := l.limit(); len(l.buf) > 2*n {
		l.buf = append(l.buf[:0], l.buf[len(l.buf)-n:]...)
	}
	return len(p), nil
}

// String is the kept log.
func (l *LogTail) String() string {
	if n := l.limit(); len(l.buf) > n {
		return string(l.buf[len(l.buf)-n:])
	}
	return string(l.buf)
}

// ReadTail reads r to its end and returns its last MaxLogBytes; a read
// error ends it early with what was read.
func ReadTail(r io.Reader) string {
	var l LogTail
	_, _ = io.Copy(&l, r)
	return l.String()
}
