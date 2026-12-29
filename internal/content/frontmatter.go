// Package content reads and edits the YAML frontmatter and body of Hugo
// Markdown files without touching anything that was not edited.
package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// BodyPath is the pseudo path used for the Markdown body.
const BodyPath = ":body"

// ErrUnsupported is returned for frontmatter formats we cannot edit yet.
var ErrUnsupported = errors.New("unsupported frontmatter")

// ErrInvalid is returned for invalid frontmatter or invalid changes.
var ErrInvalid = errors.New("invalid")

// Doc is a parsed Markdown file: YAML frontmatter plus body.
//
// Writing back keeps unchanged bytes. Changes are tracked per top-level key:
//   - an edited one-line scalar is patched in place (only its token changes);
//   - any other change re-encodes just the lines of that top-level key;
//   - new top-level keys are appended at the end of the frontmatter.
//
// If that is not possible the whole frontmatter is re-encoded.
type Doc struct {
	hadFrontmatter bool
	fmText         []byte     // frontmatter text between the delimiters
	root           *yaml.Node // the mapping node of the frontmatter
	doc            *yaml.Node // the document node (keeps head/foot comments)
	bodyLead       []byte     // blank lines right after the closing delimiter
	body           []byte     // the rest of the file

	edits   map[string][]scalarEdit // in-place scalar edits by top-level key
	changed map[string]bool         // top-level keys that need re-encoding
}

// scalarEdit records a change of an existing scalar.
type scalarEdit struct {
	node     *yaml.Node
	oldValue string
}

// Parse parses a Markdown file with optional YAML frontmatter.
func Parse(data []byte) (*Doc, error) {
	d := &Doc{edits: map[string][]scalarEdit{}, changed: map[string]bool{}}
	switch {
	case bytes.HasPrefix(data, []byte("+++")):
		return nil, fmt.Errorf("%w: TOML frontmatter is not supported yet", ErrUnsupported)
	case bytes.HasPrefix(data, []byte("{")):
		return nil, fmt.Errorf("%w: JSON frontmatter is not supported yet", ErrUnsupported)
	case bytes.HasPrefix(data, []byte("---\r\n")):
		return nil, fmt.Errorf("%w: CRLF line endings are not supported yet", ErrUnsupported)
	case bytes.HasPrefix(data, []byte("---\n")):
		d.hadFrontmatter = true
		rest := data[4:]
		end, after := findClosing(rest)
		if end < 0 {
			return nil, fmt.Errorf("%w: frontmatter has no closing ---", ErrInvalid)
		}
		d.fmText = rest[:end]
		d.splitBody(rest[after:])
	default:
		d.splitBody(data)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(d.fmText, &doc); err != nil {
		return nil, fmt.Errorf("%w YAML frontmatter: %v", ErrInvalid, err)
	}
	if doc.Kind == 0 { // empty frontmatter
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%w: frontmatter must be a YAML mapping", ErrInvalid)
	}
	d.doc = &doc
	d.root = doc.Content[0]
	return d, nil
}

// findClosing returns the offset of the closing "---" line and the offset
// right after it (including its newline).
func findClosing(b []byte) (int, int) {
	off := 0
	for {
		nl := bytes.IndexByte(b[off:], '\n')
		line, next := b[off:], len(b)
		if nl >= 0 {
			line, next = b[off:off+nl], off+nl+1
		}
		if string(bytes.TrimRight(line, " \t")) == "---" {
			return off, next
		}
		if nl < 0 {
			return -1, -1
		}
		off = next
	}
}

func (d *Doc) splitBody(b []byte) {
	i := 0
	for i < len(b) && b[i] == '\n' {
		i++
	}
	d.bodyLead = b[:i]
	d.body = b[i:]
}

// Body returns the Markdown body without the leading blank lines.
func (d *Doc) Body() string { return string(d.body) }

// Lookup finds the node at a dotted path. It returns nil if missing.
func (d *Doc) Lookup(path string) *yaml.Node {
	n := d.root
	for _, k := range strings.Split(path, ".") {
		if n.Kind != yaml.MappingNode {
			return nil
		}
		if n = mapGet(n, k); n == nil {
			return nil
		}
	}
	return n
}

func mapGet(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// Set changes the value at path. value comes from JSON decoded with
// UseNumber: string, json.Number, bool, nil, or []any of those or of
// map[string]any of those (a list of objects).
// Missing keys (also intermediate mappings) are created.
func (d *Doc) Set(path string, value any) error {
	if path == BodyPath {
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", BodyPath)
		}
		d.body = []byte(s)
		return nil
	}
	keys := strings.Split(path, ".")
	top := keys[0]
	parent := d.root
	for i, k := range keys {
		if k == "" {
			return fmt.Errorf("invalid path %q", path)
		}
		if parent.Kind != yaml.MappingNode {
			return fmt.Errorf("%q is not a mapping", strings.Join(keys[:i], "."))
		}
		child := mapGet(parent, k)
		last := i == len(keys)-1
		if child == nil {
			child = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			if last {
				child = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
			}
			parent.Content = append(parent.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, child)
			d.changed[top] = true
		}
		if last {
			return d.setNode(top, child, value)
		}
		parent = child
	}
	return nil
}

func (d *Doc) setNode(top string, n *yaml.Node, value any) error {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		return errors.New("anchors and aliases are read only")
	}
	if list, ok := value.([]any); ok {
		return d.setList(top, n, list)
	}
	if n.Kind != yaml.ScalarNode {
		*n = yaml.Node{Kind: yaml.ScalarNode}
		d.changed[top] = true
	}
	old, oldTag := n.Value, n.Tag
	if err := setScalar(n, value); err != nil {
		return err
	}
	switch {
	case n.Value == old && n.Tag == oldTag:
	case n.Line == 0 || oldTag == "!!null" && (old == "" || old == "~"):
		d.changed[top] = true // no token in the file to patch
	default:
		d.edits[top] = append(d.edits[top], scalarEdit{node: n, oldValue: old})
	}
	return nil
}

func (d *Doc) setList(top string, n *yaml.Node, items []any) error {
	old := n.Content
	if n.Kind != yaml.SequenceNode {
		*n = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		old = nil
	}
	content := make([]*yaml.Node, 0, len(items))
	for i, v := range items {
		if m, ok := v.(map[string]any); ok {
			item, err := objectNode(old, i, m)
			if err != nil {
				return fmt.Errorf("item %d: %w", i, err)
			}
			content = append(content, item)
			continue
		}
		var item *yaml.Node
		switch {
		case i < len(old) && old[i].Kind == yaml.ScalarNode:
			cp := *old[i]
			item = &cp
		case len(old) > 0:
			item = &yaml.Node{Kind: yaml.ScalarNode, Style: old[0].Style}
		default:
			item = &yaml.Node{Kind: yaml.ScalarNode}
		}
		if err := setScalar(item, v); err != nil {
			return fmt.Errorf("item %d: %w", i, err)
		}
		content = append(content, item)
	}
	if !sameNodes(old, content) {
		n.Content = content
		d.changed[top] = true
	}
	return nil
}

// objectNode builds item i of a list of objects from m. It reuses the old
// item at i (comments, flow style, quoting of each value) and takes the key
// order and the quoting of new values from the other items.
func objectNode(old []*yaml.Node, i int, m map[string]any) (*yaml.Node, error) {
	item := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if i < len(old) && old[i].Kind == yaml.MappingNode {
		cp := *old[i]
		item = &cp
	}
	// Key order: this item's, then the other items', then the rest sorted.
	var order []string
	seen := map[string]bool{}
	addKeys := func(n *yaml.Node) {
		if n.Kind != yaml.MappingNode {
			return
		}
		for j := 0; j+1 < len(n.Content); j += 2 {
			if k := n.Content[j].Value; !seen[k] {
				seen[k] = true
				order = append(order, k)
			}
		}
	}
	addKeys(item)
	for _, o := range old {
		addKeys(o)
	}
	var rest []string
	for k := range m {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	order = append(order, rest...)

	var content []*yaml.Node
	for _, k := range order {
		v, ok := m[k]
		if !ok {
			continue // removed key
		}
		switch v.(type) {
		case []any, map[string]any:
			return nil, fmt.Errorf("%q: nested values are not supported", k)
		}
		key, val := pairIn(item, k)
		if key == nil {
			key = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}
			val = &yaml.Node{Kind: yaml.ScalarNode}
			for _, o := range old {
				if _, ov := pairIn(o, k); ov != nil {
					val.Style = ov.Style
					break
				}
			}
		} else {
			cp := *val
			val = &cp
		}
		if err := setScalar(val, v); err != nil {
			return nil, fmt.Errorf("%q: %w", k, err)
		}
		content = append(content, key, val)
	}
	item.Content = content
	return item, nil
}

// pairIn returns the key and scalar value nodes of k in mapping n.
func pairIn(n *yaml.Node, k string) (*yaml.Node, *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return nil, nil
	}
	for j := 0; j+1 < len(n.Content); j += 2 {
		if n.Content[j].Value == k && n.Content[j+1].Kind == yaml.ScalarNode {
			return n.Content[j], n.Content[j+1]
		}
	}
	return nil, nil
}

// sameNodes reports whether two node lists hold the same values.
func sameNodes(a, b []*yaml.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Kind != b[i].Kind || a[i].Value != b[i].Value || a[i].Tag != b[i].Tag ||
			!sameNodes(a[i].Content, b[i].Content) {
			return false
		}
	}
	return true
}

// setScalar stores a JSON value in a scalar node, keeping its style when
// possible and its int/float kind for numbers.
func setScalar(n *yaml.Node, value any) error {
	switch v := value.(type) {
	case nil: // e.g. a cleared number
		n.Tag, n.Value, n.Style = "!!null", "null", 0
	case bool:
		n.Tag, n.Value, n.Style = "!!bool", strconv.FormatBool(v), 0
	case json.Number:
		s := v.String()
		if _, err := strconv.ParseFloat(s, 64); err != nil {
			return fmt.Errorf("invalid number %q", s)
		}
		isInt := !strings.ContainsAny(s, ".eE")
		switch {
		case n.Tag == "!!float" && isInt:
			s += ".0"
			fallthrough
		case !isInt:
			n.Tag = "!!float"
		default:
			n.Tag = "!!int"
		}
		n.Value, n.Style = s, 0
	case float64: // values that did not come through UseNumber
		return setScalar(n, json.Number(strconv.FormatFloat(v, 'f', -1, 64)))
	case int:
		return setScalar(n, json.Number(strconv.Itoa(v)))
	case string:
		if n.Tag == "!!timestamp" && looksLikeDate(v) {
			n.Value = v
			return nil
		}
		// Tag !!str makes the encoder quote values that would otherwise be
		// read as another type ("123", "yes", ...).
		n.Tag, n.Value = "!!str", v
		if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 && !strings.Contains(v, "\n") {
			n.Style = 0
		}
	default:
		return fmt.Errorf("unsupported value type %T", value)
	}
	return nil
}

// Bytes renders the file.
func (d *Doc) Bytes() ([]byte, error) {
	fm := d.fmText
	if len(d.changed) > 0 || len(d.edits) > 0 {
		var ok bool
		if fm, ok = d.splice(); !ok {
			var err error
			if fm, err = d.encodeAll(); err != nil {
				return nil, err
			}
		}
	}
	var out bytes.Buffer
	if d.hadFrontmatter || len(fm) > 0 {
		out.WriteString("---\n")
		out.Write(fm)
		out.WriteString("---\n")
		if !d.hadFrontmatter && len(d.body) > 0 {
			out.WriteString("\n")
		}
	}
	out.Write(d.bodyLead)
	out.Write(d.body)
	return out.Bytes(), nil
}

// encodeAll re-encodes the whole frontmatter (drops blank lines).
func (d *Doc) encodeAll() ([]byte, error) {
	out, err := encode(d.doc)
	if err != nil || string(out) == "{}\n" {
		return nil, err
	}
	return out, nil
}

func encode(n *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type span struct {
	start, end int
	text       string
}

// splice applies all changes as byte replacements of the original text.
func (d *Doc) splice() ([]byte, bool) {
	fm := d.fmText
	if d.root.Style&yaml.FlowStyle != 0 || len(fm) > 0 && fm[len(fm)-1] != '\n' {
		return nil, false
	}
	offs := lineOffsets(fm)
	tops := map[string]bool{}
	for k := range d.changed {
		tops[k] = true
	}
	for k := range d.edits {
		tops[k] = true
	}

	var spans []span
	hasNew := false
	for top := range tops {
		key, val := d.topPair(top)
		if key == nil {
			return nil, false
		}
		if !d.changed[top] {
			if s, ok := d.patchScalars(offs, d.edits[top]); ok {
				spans = append(spans, s...)
				continue
			}
		}
		text, ok := encodePair(key, val)
		if !ok {
			return nil, false
		}
		if key.Line == 0 { // new key
			hasNew = true
			continue
		}
		start, end, ok := d.keyRegion(offs, key.Line)
		if !ok {
			return nil, false
		}
		spans = append(spans, span{start, end, string(text)})
	}

	sort.Slice(spans, func(i, j int) bool { return spans[i].start > spans[j].start })
	out := append([]byte(nil), fm...)
	for i, s := range spans {
		if i > 0 && s.end > spans[i-1].start {
			return nil, false // overlapping changes
		}
		out = append(out[:s.start], append([]byte(s.text), out[s.end:]...)...)
	}
	// New keys go at the end, in mapping order (map iteration is random).
	if hasNew {
		out = append(out, d.appendedInOrder()...)
	}
	return out, true
}

func (d *Doc) appendedInOrder() []byte {
	var out []byte
	for i := 0; i+1 < len(d.root.Content); i += 2 {
		k := d.root.Content[i]
		if k.Line == 0 && d.changed[k.Value] {
			text, _ := encodePair(k, d.root.Content[i+1])
			out = append(out, text...)
		}
	}
	return out
}

func (d *Doc) topPair(top string) (*yaml.Node, *yaml.Node) {
	for i := 0; i+1 < len(d.root.Content); i += 2 {
		if d.root.Content[i].Value == top {
			return d.root.Content[i], d.root.Content[i+1]
		}
	}
	return nil, nil
}

// keyRegion returns the byte range of a top-level key's lines: from its line
// up to the next top-level key, minus trailing blank and comment lines.
func (d *Doc) keyRegion(offs []int, line int) (int, int, bool) {
	nLines := len(offs) - 1
	next := nLines + 1
	for i := 0; i < len(d.root.Content); i += 2 {
		if l := d.root.Content[i].Line; l > line && l < next {
			next = l
		}
	}
	end := next // exclusive, 1-based
	for end-1 > line {
		text := strings.TrimSpace(string(d.fmText[offs[end-2]:offs[end-1]]))
		if text != "" && !strings.HasPrefix(text, "#") {
			break
		}
		end--
	}
	if line < 1 || line > nLines {
		return 0, 0, false
	}
	return offs[line-1], offs[end-1], true
}

// encodePair encodes "key: value" as top-level YAML lines.
func encodePair(key, val *yaml.Node) ([]byte, bool) {
	k, v := *key, *val
	k.HeadComment, k.FootComment, v.FootComment = "", "", ""
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{&k, &v}}
	out, err := encode(m)
	return out, err == nil
}

// patchScalars replaces only the tokens of edited one-line scalars.
func (d *Doc) patchScalars(offs []int, edits []scalarEdit) ([]span, bool) {
	var spans []span
	for _, e := range edits {
		n := e.node
		if n.Line < 1 || n.Line >= len(offs) {
			return nil, false
		}
		lineStart, lineEnd := offs[n.Line-1], offs[n.Line]-1
		line := d.fmText[lineStart:lineEnd]
		start := runeOffset(line, n.Column-1)
		if start < 0 {
			return nil, false
		}
		end := tokenEnd(line, start)
		if end < 0 {
			return nil, false
		}
		// The original token must decode to the old value.
		var old string
		if err := yaml.Unmarshal(line[start:end], &old); err != nil || old != e.oldValue {
			return nil, false
		}
		text, ok := renderScalar(n)
		if !ok {
			return nil, false
		}
		spans = append(spans, span{lineStart + start, lineStart + end, text})
	}
	return spans, true
}

func lineOffsets(b []byte) []int {
	offs := []int{0}
	for i, c := range b {
		if c == '\n' {
			offs = append(offs, i+1)
		}
	}
	return offs
}

// runeOffset converts a column in characters to a byte offset.
func runeOffset(line []byte, col int) int {
	off := 0
	for i := 0; i < col; i++ {
		if off >= len(line) {
			return -1
		}
		_, size := utf8.DecodeRune(line[off:])
		off += size
	}
	return off
}

// tokenEnd finds where a one-line scalar token starting at start ends.
func tokenEnd(line []byte, start int) int {
	if start >= len(line) {
		return -1
	}
	switch line[start] {
	case '"':
		for i := start + 1; i < len(line); i++ {
			if line[i] == '\\' {
				i++
			} else if line[i] == '"' {
				return i + 1
			}
		}
		return -1
	case '\'':
		for i := start + 1; i < len(line); i++ {
			if line[i] == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					i++
					continue
				}
				return i + 1
			}
		}
		return -1
	case '|', '>', '[', '{', '&', '*', '!':
		return -1
	}
	end := len(line)
	if i := bytes.Index(line[start:], []byte(" #")); i >= 0 {
		end = start + i
	}
	return start + len(bytes.TrimRight(line[start:end], " \t"))
}

// renderScalar encodes one scalar node as a single line.
func renderScalar(n *yaml.Node) (string, bool) {
	cp := *n
	cp.HeadComment, cp.LineComment, cp.FootComment = "", "", ""
	out, err := yaml.Marshal(&cp)
	if err != nil {
		return "", false
	}
	s := strings.TrimSuffix(string(out), "\n")
	if strings.Contains(s, "\n") || s == "" {
		return "", false
	}
	return s, true
}
