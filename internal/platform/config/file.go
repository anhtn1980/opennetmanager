package config

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxConfigFile = 1 << 20

var (
	yamlLine = regexp.MustCompile(`line \d+`)
	// keyName is what an unknown key must look like to be repeated in an error.
	// Anything else may be a secret: "dsn:postgres://…" is one YAML key.
	keyName = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
)

// readFile flattens the YAML file into dotted key → value. It walks the node tree
// instead of decoding into a struct because decoder errors quote values.
func readFile(path string, p *problems) map[string]string {
	w := walker{leaves: map[string]bool{}, seen: map[string]bool{}, out: map[string]string{}, p: p}
	if path == "" {
		return w.out
	}
	data, err := readBounded(path, maxConfigFile)
	if err != nil {
		p.add("config file: cannot read: %v", err)
		return w.out
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc, extra yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if !errors.Is(err, io.EOF) { // EOF: the file is empty
			*p = append(*p, strings.TrimSpace("config file: invalid YAML "+yamlLine.FindString(err.Error())))
		}
		return w.out
	}
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		p.add("config file: only one YAML document is allowed")
	}
	for _, k := range keys {
		w.leaves[k.name] = true
	}
	for _, s := range dsnKeys {
		w.leaves[s.name], w.leaves[s.fileName] = true, true
	}
	if len(doc.Content) == 1 && !isNull(doc.Content[0]) {
		w.mapping("", doc.Content[0])
	}
	return w.out
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

type walker struct {
	leaves, seen map[string]bool
	out          map[string]string
	p            *problems
}

func (w *walker) isSection(name string) bool {
	for leaf := range w.leaves {
		if strings.HasPrefix(leaf, name+".") {
			return true
		}
	}
	return false
}

func (w *walker) mapping(prefix string, n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		where := strings.TrimSuffix(prefix, ".")
		if where == "" {
			where = "top level"
		}
		w.p.add("config file: %s (line %d): expected a mapping", where, n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		part, v, line := n.Content[i].Value, n.Content[i+1], n.Content[i].Line
		name := prefix + part
		section := w.isSection(name)
		switch {
		// A dot inside one YAML key must not address a nested key.
		case strings.Contains(part, ".") || (!w.leaves[name] && !section):
			w.unknown(prefix, part, line)
		case w.seen[name]:
			w.p.add("config file: line %d: duplicate key %q", line, name)
		case isNull(v): // "key:" without a value leaves the default.
		case section:
			w.mapping(name+".", v)
		case v.Kind == yaml.ScalarNode:
			w.out[name] = v.Value
		case v.Kind == yaml.SequenceNode && name == "tls.hosts":
			w.list(name, v)
		default:
			w.p.add("config file: %s (line %d): expected a single value (aliases are not supported)", name, line)
		}
		w.seen[name] = true
	}
}

// unknown reports a key without repeating text that does not look like a key name.
func (w *walker) unknown(prefix, part string, line int) {
	if keyName.MatchString(part) {
		w.p.add("config file: line %d: unknown key %q", line, prefix+part)
		return
	}
	where := strings.TrimSuffix(prefix, ".")
	if where == "" {
		where = "top level"
	}
	w.p.add("config file: line %d: unknown key in %s (not shown: it does not look like a key name)", line, where)
}

func (w *walker) list(name string, n *yaml.Node) {
	items := make([]string, 0, len(n.Content))
	for _, item := range n.Content {
		if item.Kind != yaml.ScalarNode || isNull(item) || strings.Contains(item.Value, ",") {
			w.p.add("config file: %s (line %d): list items must be plain strings", name, item.Line)
		}
		items = append(items, item.Value)
	}
	w.out[name] = strings.Join(items, ",")
}
