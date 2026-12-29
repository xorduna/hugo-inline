package content

import (
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Field types understood by the editor.
const (
	TypeText     = "text"
	TypeTextarea = "textarea"
	TypeMarkdown = "markdown"
	TypeNumber   = "number"
	TypeBool     = "bool"
	TypeDate     = "date"
	TypeImage    = "image"
	TypeList     = "list"
	TypeReadonly = "readonly"
	TypeObject   = "object" // item type of a list of one-level mappings
)

var validTypes = map[string]bool{
	TypeText: true, TypeTextarea: true, TypeMarkdown: true, TypeNumber: true, TypeBool: true,
	TypeDate: true, TypeImage: true, TypeList: true, TypeReadonly: true,
}

// Field groups in the panel.
const (
	GroupPage     = "page"     // shown on the current page
	GroupOther    = "other"    // not shown on the page (SEO, summaries...)
	GroupAdvanced = "advanced" // Hugo built-in keys
)

// Field is one editable value of the frontmatter, flattened to a dotted path.
type Field struct {
	Path     string    `json:"path"`
	Type     string    `json:"type"`
	ItemType string    `json:"itemType,omitempty"`
	Keys     []ItemKey `json:"keys,omitempty"` // the keys of TypeObject items
	Value    any       `json:"value"`
	Group    string    `json:"group"`
}

// ItemKey is one key of the items of a list of objects, in file order.
type ItemKey struct {
	Key  string `json:"key"`
	Type string `json:"type"`
}

// Hint is a type override and an "is on the page" marker from the template.
type Hint struct {
	Path string
	Type string // optional
}

var (
	imageKeyRe = regexp.MustCompile(`(^|_)(image|img|photo|cover|thumbnail)s?$`)
	imageExtRe = regexp.MustCompile(`(?i)\.(jpe?g|png|webp|gif|svg|avif)$`)
	dateRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}([Tt ]\d{2}:\d{2}(:\d{2}(\.\d+)?)?\s*(Z|z|[+-]\d{2}(:?\d{2})?)?)?$`)
)

// hugoKeys are Hugo's built-in frontmatter keys, grouped under "advanced".
var hugoKeys = map[string]bool{
	"aliases": true, "url": true, "slug": true, "type": true, "layout": true, "draft": true,
	"weight": true, "date": true, "publishdate": true, "pubdate": true, "expirydate": true,
	"unpublishdate": true, "lastmod": true, "modified": true, "outputs": true, "build": true,
	"_build": true, "cascade": true, "headless": true, "iscjklanguage": true, "linktitle": true,
	"markup": true, "menu": true, "menus": true, "resources": true, "sitemap": true,
	"translationkey": true, "keywords": true, "params": true,
}

func looksLikeDate(s string) bool { return dateRe.MatchString(s) }

// InferType infers the editor type of a node from its YAML tag, key and value.
func InferType(key string, n *yaml.Node) (typ, itemType string) {
	switch n.Kind {
	case yaml.ScalarNode:
		return inferScalar(key, n), ""
	case yaml.SequenceNode:
		if len(n.Content) == 0 {
			return TypeList, inferScalar(singular(key), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str"})
		}
		if _, ok := objectKeys(n); ok {
			return TypeList, TypeObject
		}
		item := ""
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				return TypeReadonly, ""
			}
			t := inferScalar(singular(key), c)
			// Long items in a list of short ones still need a textarea.
			if item == "" || t == TypeTextarea && item == TypeText {
				item = t
			}
		}
		return TypeList, item
	}
	return TypeReadonly, ""
}

// objectKeys returns the keys of a list whose items are all one-level
// mappings of scalars, with the editor type of each key.
func objectKeys(n *yaml.Node) ([]ItemKey, bool) {
	var keys []ItemKey
	index := map[string]int{}
	for _, item := range n.Content {
		if item.Kind != yaml.MappingNode || item.Anchor != "" {
			return nil, false
		}
		for i := 0; i+1 < len(item.Content); i += 2 {
			k, v := item.Content[i].Value, item.Content[i+1]
			if v.Kind != yaml.ScalarNode || v.Anchor != "" {
				return nil, false
			}
			t := inferScalar(k, v)
			j, seen := index[k]
			switch {
			case !seen:
				index[k] = len(keys)
				keys = append(keys, ItemKey{Key: k, Type: t})
			case keys[j].Type == TypeText && v.Value != "":
				keys[j].Type = t // a longer text, or an image after an empty value
			}
		}
	}
	return keys, len(n.Content) > 0
}

func singular(key string) string { return strings.TrimSuffix(key, "s") }

func inferScalar(key string, n *yaml.Node) string {
	switch n.Tag {
	case "!!int", "!!float":
		return TypeNumber
	case "!!bool":
		return TypeBool
	case "!!timestamp":
		return TypeDate
	}
	k := strings.ToLower(key)
	if imageKeyRe.MatchString(k) || imageExtRe.MatchString(n.Value) {
		return TypeImage
	}
	if len([]rune(n.Value)) > 100 || strings.Contains(n.Value, "\n") {
		return TypeTextarea
	}
	return TypeText
}

// Fields flattens the frontmatter into fields. Hints mark paths shown on the
// page and may override types. Hinted paths missing from the file are added
// with an empty value so the user can fill them.
func (d *Doc) Fields(hints []Hint) []Field {
	hintType := map[string]string{}
	onPage := map[string]bool{}
	for _, h := range hints {
		if h.Type != "" && validTypes[h.Type] {
			hintType[h.Path] = h.Type
		}
		top := strings.SplitN(h.Path, ".", 2)[0]
		onPage[top] = true
	}
	group := func(path string) string {
		top := strings.SplitN(path, ".", 2)[0]
		switch {
		case onPage[top]:
			return GroupPage
		case hugoKeys[strings.ToLower(top)]:
			return GroupAdvanced
		}
		return GroupOther
	}

	var fields []Field
	seen := map[string]bool{}
	var walk func(prefix string, m *yaml.Node)
	walk = func(prefix string, m *yaml.Node) {
		for i := 0; i+1 < len(m.Content); i += 2 {
			key, val := m.Content[i].Value, m.Content[i+1]
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			if val.Kind == yaml.MappingNode && len(val.Content) > 0 && hintType[path] == "" {
				walk(path, val)
				continue
			}
			f := Field{Path: path, Group: group(path)}
			f.Type, f.ItemType = InferType(key, val)
			if t := hintType[path]; t != "" && t != f.Type && compatible(t, val) {
				f.Type = t
			}
			if f.Type == TypeList && f.ItemType == TypeObject {
				f.Keys, _ = objectKeys(val)
			}
			f.Value = nodeValue(val, f.Type)
			fields = append(fields, f)
			seen[path] = true
		}
	}
	walk("", d.root)

	for _, h := range hints {
		if h.Path == BodyPath || seen[h.Path] || h.Path == "" {
			continue
		}
		if n := d.Lookup(h.Path); n != nil {
			continue // a mapping that was flattened
		}
		seen[h.Path] = true
		t := hintType[h.Path]
		if t == "" {
			t = inferScalar(h.Path[strings.LastIndex(h.Path, ".")+1:], &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str"})
		}
		f := Field{Path: h.Path, Type: t, Group: GroupPage, Value: ""}
		switch t {
		case TypeList:
			f.ItemType, f.Value = TypeText, []any{}
		case TypeBool:
			f.Value = false
		case TypeNumber:
			f.Value = nil
		}
		fields = append(fields, f)
	}
	return fields
}

// compatible reports whether a hinted type can be used for a node.
func compatible(t string, n *yaml.Node) bool {
	switch t {
	case TypeList:
		return n.Kind == yaml.SequenceNode
	case TypeReadonly:
		return true
	case TypeNumber, TypeBool:
		return false // never reinterpret strings as numbers or bools
	}
	return n.Kind == yaml.ScalarNode && (n.Tag == "!!str" || n.Tag == "!!null" || t == TypeDate && n.Tag == "!!timestamp")
}

// nodeValue converts a node to a JSON friendly value.
func nodeValue(n *yaml.Node, typ string) any {
	switch typ {
	case TypeReadonly:
		out, err := yaml.Marshal(n)
		if err != nil {
			return ""
		}
		return strings.TrimSuffix(string(out), "\n")
	case TypeList:
		items := []any{}
		for _, c := range n.Content {
			if c.Kind == yaml.MappingNode {
				m := map[string]any{}
				for i := 0; i+1 < len(c.Content); i += 2 {
					m[c.Content[i].Value] = scalarValue(c.Content[i+1])
				}
				items = append(items, m)
				continue
			}
			items = append(items, scalarValue(c))
		}
		return items
	}
	return scalarValue(n)
}

func scalarValue(n *yaml.Node) any {
	switch n.Tag {
	case "!!int":
		if v, err := strconv.ParseInt(n.Value, 0, 64); err == nil {
			return v
		}
	case "!!float":
		if v, err := strconv.ParseFloat(n.Value, 64); err == nil {
			return v
		}
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err == nil {
			return b
		}
	case "!!null":
		return ""
	}
	return n.Value
}
