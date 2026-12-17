package main

import (
	"flag"
	"fmt"
	"io"

	"go.yaml.in/yaml/v4"
)

// runValidate checks the repository's august.yml and, with -print, shows
// the config a run would use: the file laid over what detection found.
func runValidate(args []string, stdout, stderr io.Writer) int {
	var show *bool
	rp, rf, code := openCommand("validate", args, stdout, stderr, func(fs *flag.FlagSet) {
		show = fs.Bool("print", false, "print the resolved config, with the evidence for each detected or default value")
	})
	if rp == nil {
		return code
	}
	defer func() { _ = rp.root.Close() }()
	if rp.file == "" {
		_, _ = fmt.Fprintln(stderr, "august: no august.yml; a run uses what detection finds (see -print)")
	} else {
		_, _ = fmt.Fprintf(stderr, "august: %s is valid\n", rp.file)
	}
	if *show {
		if err := printResolved(stdout, rp); err != nil {
			_, _ = fmt.Fprintln(stderr, "august validate:", err)
			return exitError
		}
	}
	if rp.config.App.Port == 0 {
		msg := "the app's port is unknown: detection found none, so a run would stop before testing; set app.port"
		if rf.annotate == "github" {
			githubError(stdout, rf.dir, 0, "august.yml: no port", msg)
		} else {
			_, _ = fmt.Fprintln(stderr, "august:", msg)
		}
		return exitFailed
	}
	return exitOK
}

// printResolved writes the resolved config as YAML, then the evidence
// behind each value August chose, as comments.
func printResolved(w io.Writer, rp *repo) error {
	var n yaml.Node
	if err := n.Encode(rp.config); err != nil {
		return err
	}
	prune(&n)
	b, err := yaml.Marshal(&n)
	if err != nil {
		return err
	}
	source := rp.file
	if source == "" {
		source = "none"
	}
	_, _ = fmt.Fprintf(w, "# The config a run uses. august.yml: %s\n%s", source, b)
	if len(rp.reasons) > 0 {
		_, _ = fmt.Fprintln(w, "\n# Detected or default values, and why:")
	}
	for _, r := range rp.reasons {
		_, _ = fmt.Fprintf(w, "#   %s = %q  (%s)\n", r.Field, r.Value, r.Evidence)
	}
	return nil
}

// prune drops unset fields (empty, zero, null) from mappings, so the
// printed config shows only what is set.
func prune(n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		for _, c := range n.Content {
			prune(c)
		}
		return
	}
	kept := n.Content[:0]
	for i := 0; i+1 < len(n.Content); i += 2 {
		v := n.Content[i+1]
		prune(v)
		if !unset(v) {
			kept = append(kept, n.Content[i], v)
		}
	}
	n.Content = kept
}

func unset(n *yaml.Node) bool {
	switch n.Kind {
	case yaml.ScalarNode:
		return n.Tag == "!!null" || (n.Tag == "!!str" && n.Value == "") || (n.Tag == "!!int" && n.Value == "0")
	case yaml.MappingNode, yaml.SequenceNode:
		return len(n.Content) == 0
	default:
		return false
	}
}
