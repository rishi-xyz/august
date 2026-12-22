package config

import (
	"bytes"
	"fmt"

	"go.yaml.in/yaml/v4"
)

// YAML writes c as an august.yml holding only the fields that are set.
func (c Config) YAML() ([]byte, error) {
	var n yaml.Node
	if err := n.Encode(c); err != nil {
		return nil, fmt.Errorf("encode the config: %w", err)
	}
	prune(&n, "")
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&n); err != nil {
		return nil, fmt.Errorf("write the config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("write the config: %w", err)
	}
	return b.Bytes(), nil
}

// prune drops unset fields (empty, zero, null) from mappings; path is n's.
// Entries of the maps people key themselves are kept: a service without a
// version ("redis: {}") and an empty variable both mean something.
func prune(n *yaml.Node, path string) {
	if n.Kind != yaml.MappingNode {
		for _, c := range n.Content {
			prune(c, path)
		}
		return
	}
	keyed := path == "services" || path == "app.env"
	kept := n.Content[:0]
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		prune(v, join(path, k.Value))
		if keyed || !unset(v) {
			kept = append(kept, k, v)
		}
	}
	n.Content = kept
}

// unset reports a zero value. A false is not one: the config's booleans
// are pointers, null when unset.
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
