package token

import (
	"bytes"
	"testing"
)

func TestNew(t *testing.T) {
	t.Parallel()
	a, ha := New()
	b, _ := New()
	if len(a) != 43 || a == b || len(ha) != 32 || !bytes.Equal(ha, Hash(a)) {
		t.Errorf("New = %q (%x), %q", a, ha, b)
	}
}
