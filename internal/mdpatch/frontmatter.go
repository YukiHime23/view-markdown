package mdpatch

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/antigravity/mdui/internal/mdscan"
	"gopkg.in/yaml.v3"
)

func applyPatchFrontmatter(raw []byte, doc *mdscan.ParsedDocument, op PatchFrontmatterOp) (PatchResult, error) {
	if len(op.Upserts) == 0 && len(op.Deletions) == 0 {
		return noopResult(raw), nil
	}
	if doc == nil {
		return PatchResult{}, ErrBlockNotFound
	}
	if doc.Frontmatter != nil && !doc.Frontmatter.Valid {
		return PatchResult{}, ErrInvalidYAML
	}

	le := lineEndingForDoc(doc)

	// Case 1: No existing frontmatter
	if doc.Frontmatter == nil {
		if len(op.Upserts) == 0 {
			return noopResult(raw), nil
		}

		delSet := make(map[string]bool, len(op.Deletions))
		for _, k := range op.Deletions {
			delSet[k] = true
		}

		root := &yaml.Node{Kind: yaml.MappingNode}
		docNode := yaml.Node{
			Kind:    yaml.DocumentNode,
			Content: []*yaml.Node{root},
		}

		for _, entry := range op.Upserts {
			valNode, err := valueToYAMLNode(entry.Value, nil, entry.PreserveStyle)
			if err != nil {
				return PatchResult{}, err
			}
			upsertMappingEntry(root, entry.Key, valNode, entry.PreserveStyle)
		}

		// If Deletions remove keys not re-upserted, they weren't present anyway.
		// If empty after ops, no-op.
		if len(root.Content) == 0 {
			return noopResult(raw), nil
		}

		encodedYAML, err := encodeYAMLNode(&docNode, 2, le)
		if err != nil {
			return PatchResult{}, err
		}

		insertPos := 0
		if doc.Style.HasUTF8BOM && len(raw) >= 3 {
			insertPos = 3
		}

		var buf bytes.Buffer
		buf.WriteString("---")
		buf.WriteString(le)
		buf.WriteString(encodedYAML)
		buf.WriteString("---")
		buf.WriteString(le)
		buf.WriteString(le)

		return splice(raw, []byteEdit{{
			Start:       insertPos,
			End:         insertPos,
			Replacement: buf.Bytes(),
		}})
	}

	// Case 2: Existing valid frontmatter
	fmRange, ok := doc.RangeIndex[doc.Frontmatter.ID]
	if !ok {
		return PatchResult{}, fmt.Errorf("%w: frontmatter %s", ErrBlockNotFound, doc.Frontmatter.ID)
	}
	if fmRange.Start < 0 || fmRange.End < fmRange.Start || fmRange.End > len(raw) {
		return PatchResult{}, fmt.Errorf("%w: invalid frontmatter range", ErrOverlappingEdits)
	}

	rawYAML := normalizeToLF(doc.Frontmatter.RawYAML)
	var docNode yaml.Node
	if strings.TrimSpace(rawYAML) != "" {
		if err := yaml.Unmarshal([]byte(rawYAML), &docNode); err != nil {
			return PatchResult{}, fmt.Errorf("%w: %v", ErrInvalidYAML, err)
		}
	}

	if docNode.Kind == 0 || len(docNode.Content) == 0 {
		docNode = yaml.Node{
			Kind:    yaml.DocumentNode,
			Content: []*yaml.Node{{Kind: yaml.MappingNode}},
		}
	}

	root := docNode.Content[0]
	if root.Kind != yaml.MappingNode {
		return PatchResult{}, ErrInvalidYAML
	}

	mutated := false

	if len(op.Deletions) > 0 {
		delSet := make(map[string]bool, len(op.Deletions))
		for _, k := range op.Deletions {
			delSet[k] = true
		}
		filtered := make([]*yaml.Node, 0, len(root.Content))
		for i := 0; i+1 < len(root.Content); i += 2 {
			kNode := root.Content[i]
			vNode := root.Content[i+1]
			if delSet[kNode.Value] {
				mutated = true
				continue
			}
			filtered = append(filtered, kNode, vNode)
		}
		root.Content = filtered
	}

	for _, entry := range op.Upserts {
		existingIdx := findMappingKey(root, entry.Key)
		var oldVal *yaml.Node
		if existingIdx >= 0 {
			oldVal = root.Content[existingIdx+1]
		}
		valNode, err := valueToYAMLNode(entry.Value, oldVal, entry.PreserveStyle)
		if err != nil {
			return PatchResult{}, err
		}
		if existingIdx >= 0 {
			if yamlNodesEqual(oldVal, valNode) {
				continue
			}
			valNode.HeadComment = oldVal.HeadComment
			valNode.LineComment = oldVal.LineComment
			valNode.FootComment = oldVal.FootComment
			root.Content[existingIdx+1] = valNode
			mutated = true
		} else {
			upsertMappingEntry(root, entry.Key, valNode, entry.PreserveStyle)
			mutated = true
		}
	}

	if !mutated {
		return noopResult(raw), nil
	}

	// If all keys were deleted, remove the entire frontmatter block cleanly
	// without touching body bytes or UTF-8 BOM.
	if len(root.Content) == 0 {
		return splice(raw, []byteEdit{{
			Start:       fmRange.Start,
			End:         fmRange.End,
			Replacement: nil,
		}})
	}

	indent := detectYAMLIndent(rawYAML)
	encodedYAML, err := encodeYAMLNode(&docNode, indent, le)
	if err != nil {
		return PatchResult{}, err
	}

	closeDelim := doc.Frontmatter.ClosingDelimiter
	if closeDelim != "..." {
		closeDelim = "---"
	}

	origSlice := raw[fmRange.Start:fmRange.End]
	closeEOL := ""
	if len(origSlice) > 0 && origSlice[len(origSlice)-1] == '\n' {
		closeEOL = le
	}

	var buf bytes.Buffer
	buf.WriteString("---")
	buf.WriteString(le)
	buf.WriteString(encodedYAML)
	buf.WriteString(closeDelim)
	buf.WriteString(closeEOL)

	rep := buf.Bytes()
	if bytes.Equal(origSlice, rep) {
		return noopResult(raw), nil
	}

	return splice(raw, []byteEdit{{
		Start:       fmRange.Start,
		End:         fmRange.End,
		Replacement: rep,
	}})
}

func findMappingKey(root *yaml.Node, key string) int {
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func upsertMappingEntry(root *yaml.Node, key string, valNode *yaml.Node, preserveStyle bool) {
	idx := findMappingKey(root, key)
	if idx >= 0 {
		oldVal := root.Content[idx+1]
		valNode.HeadComment = oldVal.HeadComment
		valNode.LineComment = oldVal.LineComment
		valNode.FootComment = oldVal.FootComment
		root.Content[idx+1] = valNode
		return
	}
	keyNode := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: key,
	}
	root.Content = append(root.Content, keyNode, valNode)
}

func valueToYAMLNode(val any, oldVal *yaml.Node, preserveStyle bool) (*yaml.Node, error) {
	var node *yaml.Node

	switch v := val.(type) {
	case nil:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	case *yaml.Node:
		if v == nil {
			node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
		} else {
			cp := *v
			node = &cp
		}
	case yaml.Node:
		cp := v
		node = &cp
	case string:
		tag := "!!str"
		if oldVal != nil && oldVal.Kind == yaml.ScalarNode && oldVal.Tag == "!!timestamp" && isYAMLDateString(v) {
			tag = "!!timestamp"
		}
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: v}
	case bool:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(v)}
	case int:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(v)}
	case int64:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(v, 10)}
	case int32:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(int64(v), 10)}
	case uint:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatUint(uint64(v), 10)}
	case uint64:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatUint(v, 10)}
	case float64:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: strconv.FormatFloat(v, 'f', -1, 64)}
	case float32:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: strconv.FormatFloat(float64(v), 'f', -1, 32)}
	case time.Time:
		node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: v.Format(time.RFC3339)}
	default:
		raw, err := yaml.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidYAML, err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidYAML, err)
		}
		if len(doc.Content) == 0 {
			node = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
		} else {
			node = doc.Content[0]
		}
	}

	if oldVal != nil {
		// Always preserve sequence/mapping flow vs block style on existing keys unless
		// caller explicitly supplied a styled yaml.Node.
		if _, isExplicitNode := val.(*yaml.Node); !isExplicitNode {
			if _, isExplicitVal := val.(yaml.Node); !isExplicitVal {
				if oldVal.Kind == yaml.SequenceNode && node.Kind == yaml.SequenceNode && oldVal.Style != 0 {
					node.Style = oldVal.Style
				}
				if oldVal.Kind == yaml.MappingNode && node.Kind == yaml.MappingNode && oldVal.Style != 0 {
					node.Style = oldVal.Style
				}
			}
		}
		if preserveStyle && oldVal.Kind == yaml.ScalarNode && node.Kind == yaml.ScalarNode {
			if oldVal.Style == yaml.DoubleQuotedStyle || oldVal.Style == yaml.SingleQuotedStyle {
				node.Style = oldVal.Style
			}
		}
	}

	return node, nil
}

func encodeYAMLNode(docNode *yaml.Node, indent int, le string) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(indent)
	if err := enc.Encode(docNode); err != nil {
		_ = enc.Close()
		return "", fmt.Errorf("%w: %v", ErrInvalidYAML, err)
	}
	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidYAML, err)
	}

	out := normalizeToLF(buf.String())
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	if le == "\r\n" {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return out, nil
}

func detectYAMLIndent(rawYAML string) int {
	lines := strings.Split(rawYAML, "\n")
	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		spaces := len(line) - len(trimmed)
		if spaces >= 2 && spaces <= 8 {
			return spaces
		}
	}
	return 2
}

func isYAMLDateString(s string) bool {
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		_, err := time.Parse("2006-01-02", s)
		return err == nil
	}
	if len(s) >= 20 && (s[10] == 'T' || s[10] == 't') {
		_, err := time.Parse(time.RFC3339Nano, s)
		return err == nil
	}
	return false
}

func yamlNodesEqual(a, b *yaml.Node) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Tag != b.Tag || a.Value != b.Value || a.Style != b.Style {
		return false
	}
	if len(a.Content) != len(b.Content) {
		return false
	}
	for i := range a.Content {
		if !yamlNodesEqual(a.Content[i], b.Content[i]) {
			return false
		}
	}
	return true
}
