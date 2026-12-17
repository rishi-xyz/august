package report

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// brief is one line per case: path / class / name, status, message, place.
func brief(c Case) string {
	s := fmt.Sprintf("%s / %s / %s: %s", strings.Join(c.Path, " > "), c.Class, c.Name, c.Status)
	if c.Flaky {
		s += " (flaky)"
	}
	if c.Message != "" {
		s += " " + c.Message
	}
	if c.File != "" {
		s += fmt.Sprintf(" @%s:%d", c.File, c.Line)
	}
	return s
}

func parseFile(t *testing.T, format, name string) *Report {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r, err := Parse(format, f)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestParse reads one fixture per common writer. The expected lines are
// written out by hand, not derived from the parser.
func TestParse(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		format, file string
		want         []string
	}{
		{FormatJUnit, "jest.xml", []string{
			"Login form / Login form submits valid credentials / Login form submits valid credentials: passed",
			"Login form / Login form shows an error for a wrong password / Login form shows an error for a wrong password: failed",
			"Login form / Login form remembers the email / Login form remembers the email: skipped",
			"Cart / Cart adds an item / Cart adds an item: passed",
		}},
		{FormatJUnit, "pytest.xml", []string{
			"pytest / tests.test_orders / test_total: passed @tests/test_orders.py:11",
			"pytest / tests.test_orders / test_discount[10-percent]: failed assert 90 == 80 @tests/test_orders.py:20",
			`pytest / tests.test_orders / test_refund: errored failed on setup with "KeyError: 'db'" @tests/test_orders.py:30`,
			"pytest / tests.test_orders / test_slow: skipped slow test @tests/test_orders.py:40",
			"pytest / tests.test_orders / test_new_api: skipped not implemented @tests/test_orders.py:50",
		}},
		{FormatJUnit, "gotest.xml", []string{
			"example.com/shop/cart / example.com/shop/cart / TestAdd: passed",
			"example.com/shop/cart / example.com/shop/cart / TestRemove/last_item: failed Failed",
			"example.com/shop/cart / example.com/shop/cart / TestCheckout: skipped Skipped",
			"example.com/shop/broken / example.com/shop/broken / [build failed]: errored Build error",
		}},
		{FormatJUnit, "surefire.xml", []string{
			"com.example.shop.OrderServiceTest / com.example.shop.OrderServiceTest / placesAnOrder: passed",
			"com.example.shop.OrderServiceTest / com.example.shop.OrderServiceTest / retriesPayment: passed (flaky)",
			"com.example.shop.OrderServiceTest / com.example.shop.OrderServiceTest / cancelsAnOrder: failed expected: <true> but was: <false>",
			"com.example.shop.OrderServiceTest / com.example.shop.OrderServiceTest / refunds: errored java.lang.NullPointerException",
		}},
		{FormatJUnit, "nested.xml", []string{
			"e2e > checkout /  / pays by card: failed timeout",
			"crashed /  / (suite): errored the suite reported 1 failures or errors but no test cases",
			"hooks /  / never ran: skipped",
			"hooks /  / (suite): errored beforeAll hook failed",
		}},
		{FormatTAP, "node.tap", []string{
			"cart /  / adds an item: passed",
			"cart /  / removes the last item: failed Expected values to be strictly equal: @src/cart.test.js:12",
			" /  / health: passed",
		}},
		{FormatTAP, "tap14.tap", []string{
			" /  / parses # in a name: passed",
			" /  / rounds totals: failed expected 10.00, got 9.99",
			" /  / exports PDFs: skipped skip no headless browser here",
			" /  / supports refunds: skipped todo not built yet",
			"checkout /  / shows the total: passed",
			"checkout /  / (missing tests): errored the plan announced 3 tests but 1 ran",
			" /  / an unnumbered failure: failed",
		}},
		{FormatTAP, "bail.tap", []string{
			" /  / connects: passed",
			" /  / Bail out!: errored database unreachable",
		}},
	} {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			r := parseFile(t, tt.format, tt.file)
			var got []string
			for _, c := range r.Cases {
				got = append(got, brief(c))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("cases:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// TestParseKeepsFailureText checks what a failing case carries, and that a
// passing case carries none.
func TestParseKeepsFailureText(t *testing.T) {
	t.Parallel()
	r := parseFile(t, FormatJUnit, "pytest.xml")
	discount, total := r.Cases[1], r.Cases[0]
	if !strings.Contains(discount.Detail, "E       assert 90 == 80") || discount.Output != "computing discount <10%>" {
		t.Errorf("failure text: %+v", discount)
	}
	if total.Detail != "" || total.Output != "" {
		t.Errorf("passing case kept text: %+v", total)
	}
	sf := parseFile(t, FormatJUnit, "surefire.xml")
	if c := sf.Cases[2]; !strings.Contains(c.Detail, "OrderServiceTest.java:57") || c.Output != "cancelling order 42" {
		t.Errorf("surefire failure: %+v", c)
	}
	tp := parseFile(t, FormatTAP, "tap14.tap")
	if c := tp.Cases[1]; !strings.HasPrefix(c.Detail, `message: "expected 10.00, got 9.99"`) {
		t.Errorf("TAP YAML: %q", c.Detail)
	}
}

// TestParseRefuses checks hostile and broken reports fail fast with the
// right error, never expanding entities or reading without bound.
func TestParseRefuses(t *testing.T) {
	t.Parallel()
	laughs := `<?xml version="1.0"?>
<!DOCTYPE lolz [<!ENTITY lol "lol"><!ENTITY lol1 "&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;">
<!ENTITY lol2 "&lol1;&lol1;&lol1;&lol1;&lol1;&lol1;&lol1;&lol1;&lol1;&lol1;">
<!ENTITY lol3 "&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;">]>
<testsuite name="x"><testcase name="&lol3;"/></testsuite>`
	xxe := `<?xml version="1.0"?>
<!DOCTYPE r [<!ENTITY xxe SYSTEM "file:///etc/passwd">]>
<testsuite name="x"><testcase name="t"><failure>&xxe;</failure></testcase></testsuite>`
	deep := strings.Repeat("<testsuite>", MaxDepth+1) + strings.Repeat("</testsuite>", MaxDepth+1)
	deepTAP := strings.Repeat(" ", 4*(MaxDepth+1)) + "ok 1 - deep\n"
	for _, tt := range []struct {
		name, format string
		in           io.Reader
		want         error
	}{
		{"billion laughs", FormatJUnit, strings.NewReader(laughs), ErrInvalid},
		{"external entity", FormatJUnit, strings.NewReader(xxe), ErrInvalid},
		{"any DOCTYPE", FormatJUnit, strings.NewReader(`<!DOCTYPE testsuite><testsuite/>`), ErrInvalid},
		{"undeclared entity", FormatJUnit, strings.NewReader(`<testsuite><testcase name="&x;"/></testsuite>`), ErrInvalid},
		{"not JUnit", FormatJUnit, strings.NewReader(`<html><body>404</body></html>`), ErrInvalid},
		{"empty", FormatJUnit, strings.NewReader(""), ErrInvalid},
		{"truncated", FormatJUnit, strings.NewReader(`<testsuite><testcase name="a">`), ErrInvalid},
		{"deep XML", FormatJUnit, strings.NewReader(deep), ErrTooLarge},
		{"gigantic XML", FormatJUnit, io.MultiReader(strings.NewReader("<testsuite><system-out>"), endless('x')), ErrTooLarge},
		{"not TAP", FormatTAP, strings.NewReader("PASS src/a.test.ts\nTests: 3 passed\n"), ErrInvalid},
		{"deep TAP", FormatTAP, strings.NewReader(deepTAP), ErrTooLarge},
		{"gigantic TAP", FormatTAP, io.MultiReader(strings.NewReader("1..1\n"), endless('#')), ErrTooLarge},
		{"unknown format", "xunit", strings.NewReader(""), ErrInvalid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Parse(tt.format, tt.in)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			// Refused for declaring entities, not for using undefined ones.
			if slices.Contains([]string{"billion laughs", "external entity", "any DOCTYPE"}, tt.name) {
				if err == nil || !strings.Contains(err.Error(), "DOCTYPE") {
					t.Errorf("err = %v, want a DOCTYPE refusal", err)
				}
			}
		})
	}
}

// TestParseBoundsText checks huge failures and many cases stay within the
// caps: text per field, text in total, and the number of cases.
func TestParseBoundsText(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("é", MaxText) // two bytes a rune: over MaxText
	var b strings.Builder
	b.WriteString("<testsuite>")
	n := maxTotalText / MaxText // each keeps two fields of MaxText: twice the total
	for i := range n {
		fmt.Fprintf(&b, `<testcase name="t%d"><failure message="m">%s</failure><system-out>%s</system-out></testcase>`, i, big, big)
	}
	b.WriteString("</testsuite>")
	r, err := Parse(FormatJUnit, strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, c := range r.Cases {
		for _, s := range []string{c.Detail, c.Output} {
			if len(s) > MaxText || !strings.HasPrefix(big, s) {
				t.Fatalf("a field of %d bytes, or cut inside a rune", len(s))
			}
		}
		total += len(c.Detail) + len(c.Output)
	}
	if len(r.Cases) != n || total > maxTotalText || total < maxTotalText-MaxText {
		t.Errorf("%d cases, %d bytes of text; want %d cases, about %d bytes", len(r.Cases), total, n, maxTotalText)
	}

	many := strings.Repeat("ok\n", MaxCases+1)
	if _, err := Parse(FormatTAP, strings.NewReader(many)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("%d cases: err = %v", MaxCases+1, err)
	}
	long := "not ok 1 - " + strings.Repeat("x", 4*MaxText) + "\n1..1\n"
	r, err = Parse(FormatTAP, strings.NewReader(long))
	if err != nil || len(r.Cases) != 1 || len(r.Cases[0].Name) > MaxText {
		t.Errorf("long line: %v %v", err, r)
	}
}

// endless is an unending stream of one byte.
type endless byte

func (e endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(e)
	}
	return len(p), nil
}
