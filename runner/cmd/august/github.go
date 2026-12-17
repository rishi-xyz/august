package main

import (
	"fmt"
	"io"
	"strings"
)

// GitHub Actions workflow commands
// (https://docs.github.com/actions/reference/workflow-commands-for-github-actions).
// Every value is escaped, so text from the repository is one line and can
// never start a command of its own.
var (
	githubData     = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	githubProperty = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
)

// githubError writes an error annotation on file (a path from the
// workspace root) at line; line 0 means the whole file.
func githubError(w io.Writer, file string, line int, title, msg string) {
	props := "file=" + githubProperty.Replace(file)
	if line > 0 {
		props += fmt.Sprintf(",line=%d", line)
	}
	props += ",title=" + githubProperty.Replace(title)
	_, _ = fmt.Fprintf(w, "::error %s::%s\n", props, githubData.Replace(msg))
}
