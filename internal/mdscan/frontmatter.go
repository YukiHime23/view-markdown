package mdscan

import (
	"bytes"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

func parseFrontmatter(raw []byte, hasBOM bool, li *lineIndex) (*FrontmatterBlock, ByteRange, bool, int, []ScanWarning) {
	bodyStart := 0
	if hasBOM {
		bodyStart = len(utf8BOM)
	}
	if li.numLines < 2 {
		return nil, ByteRange{}, false, bodyStart, nil
	}

	firstEnd := li.lineEndWithNL(0)
	// Opening line must end with a newline so there are subsequent lines.
	if firstEnd == len(raw) && (len(raw) == 0 || raw[len(raw)-1] != '\n') {
		return nil, ByteRange{}, false, bodyStart, nil
	}
	firstLine := li.raw[bodyStart:firstEnd]
	firstLine = trimRightLineEndingAndSpaces(firstLine)
	if !bytes.Equal(firstLine, []byte("---")) {
		return nil, ByteRange{}, false, bodyStart, nil
	}

	closeIdx := -1
	closeDelim := ""
	for i := 1; i < li.numLines; i++ {
		content := bytes.TrimRight(li.lineContent(i), " \t")
		if bytes.Equal(content, []byte("---")) {
			closeIdx = i
			closeDelim = "---"
			break
		}
		if bytes.Equal(content, []byte("...")) {
			closeIdx = i
			closeDelim = "..."
			break
		}
	}
	if closeIdx == -1 {
		return nil, ByteRange{}, false, bodyStart, nil
	}

	yamlStart := li.lineStart(1)
	yamlEnd := li.lineStart(closeIdx)
	rawYAML := string(raw[yamlStart:yamlEnd])
	fmEnd := li.lineEndWithNL(closeIdx)
	fmRange := ByteRange{Start: bodyStart, End: fmEnd}

	fm := &FrontmatterBlock{
		RawYAML:          rawYAML,
		ClosingDelimiter: closeDelim,
		Valid:            true,
		Fields:           []FrontmatterField{},
	}

	var warnings []ScanWarning
	var docNode yaml.Node
	if err := yaml.Unmarshal([]byte(rawYAML), &docNode); err != nil {
		fm.Valid = false
		fm.ParseError = err.Error()
		warnings = append(warnings, ScanWarning{
			Code:    "FRONTMATTER_INVALID_YAML",
			Message: err.Error(),
			Line:    1,
		})
		return fm, fmRange, true, fmEnd, warnings
	}

	if docNode.Kind == yaml.DocumentNode && len(docNode.Content) > 0 {
		root := docNode.Content[0]
		if root.Kind != yaml.MappingNode {
			fm.Valid = false
			fm.ParseError = "frontmatter root must be a YAML mapping"
			warnings = append(warnings, ScanWarning{
				Code:    "FRONTMATTER_INVALID_YAML",
				Message: fm.ParseError,
				Line:    1,
			})
			return fm, fmRange, true, fmEnd, warnings
		}
		for i := 0; i+1 < len(root.Content); i += 2 {
			kNode := root.Content[i]
			vNode := root.Content[i+1]
			kind, val := inferYAMLField(vNode, 0)
			var fieldRawYAML string
			if kind == "map" || kind == "list" {
				fieldRawYAML = encodeYAMLFieldNode(vNode)
			}
			fm.Fields = append(fm.Fields, FrontmatterField{
				Key:     kNode.Value,
				Kind:    kind,
				Value:   val,
				RawYAML: fieldRawYAML,
			})
		}
	}

	return fm, fmRange, true, fmEnd, warnings
}

func trimRightLineEndingAndSpaces(b []byte) []byte {
	b = bytes.TrimSuffix(b, []byte("\n"))
	b = bytes.TrimSuffix(b, []byte("\r"))
	return bytes.TrimRight(b, " \t")
}

func inferYAMLField(node *yaml.Node, depth int) (string, any) {
	if node == nil || depth > 16 {
		return "null", nil
	}
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		return inferYAMLField(node.Alias, depth+1)
	}
	switch node.Kind {
	case yaml.MappingNode:
		m := make(map[string]any, len(node.Content)/2)
		for i := 0; i+1 < len(node.Content); i += 2 {
			k := node.Content[i].Value
			_, v := inferYAMLField(node.Content[i+1], depth+1)
			m[k] = v
		}
		return "map", m
	case yaml.SequenceNode:
		s := make([]any, 0, len(node.Content))
		for _, item := range node.Content {
			_, v := inferYAMLField(item, depth+1)
			s = append(s, v)
		}
		return "list", s
	case yaml.ScalarNode:
		switch node.Tag {
		case "!!null":
			return "null", nil
		case "!!bool":
			var b bool
			if err := node.Decode(&b); err == nil {
				return "bool", b
			}
			return "bool", node.Value == "true"
		case "!!int":
			var iv int64
			if err := node.Decode(&iv); err == nil {
				return "number", iv
			}
			var fv float64
			if err := node.Decode(&fv); err == nil {
				return "number", fv
			}
			return "number", node.Value
		case "!!float":
			var fv float64
			if err := node.Decode(&fv); err == nil {
				return "number", fv
			}
			return "number", node.Value
		case "!!timestamp":
			return "date", node.Value
		default:
			if isDateString(node.Value) {
				return "date", node.Value
			}
			return "string", node.Value
		}
	default:
		return "string", node.Value
	}
}

func isDateString(s string) bool {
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

func encodeYAMLFieldNode(node *yaml.Node) string {
	if node == nil {
		return ""
	}
	target := node
	if target.Kind == yaml.AliasNode && target.Alias != nil {
		target = target.Alias
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(target); err != nil {
		_ = enc.Close()
		return ""
	}
	if err := enc.Close(); err != nil {
		return ""
	}
	out := strings.ReplaceAll(buf.String(), "\r\n", "\n")
	return strings.TrimRight(out, "\n")
}
