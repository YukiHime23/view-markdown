package config

import (
	"fmt"
	"os"
	"strings"
	"unicode"
)

// ParseDotEnv parses dotenv-formatted bytes supporting UTF-8 BOM, CRLF/LF,
// blank lines, # comments, optional "export " prefixes, single/double quotes
// (with basic escapes in double quotes), and inline comments.
func ParseDotEnv(data []byte) (map[string]string, error) {
	// Strip UTF-8 BOM if present.
	content := string(data)
	content = strings.TrimPrefix(content, "\xef\xbb\xbf")
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")

	values := make(map[string]string)
	lines := strings.Split(content, "\n")

	for i, rawLine := range lines {
		lineNum := i + 1
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Optional leading "export " prefix.
		if strings.HasPrefix(line, "export") && len(line) > len("export") {
			next := rune(line[len("export")])
			if next == ' ' || next == '\t' {
				line = strings.TrimSpace(line[len("export"):])
			}
		}

		eqIdx := strings.IndexByte(line, '=')
		if eqIdx < 0 {
			return nil, fmt.Errorf("dotenv line %d: missing '=' separator", lineNum)
		}

		key := strings.TrimSpace(line[:eqIdx])
		if !isValidEnvKey(key) {
			return nil, fmt.Errorf("dotenv line %d: invalid key %q", lineNum, key)
		}

		rawVal := strings.TrimLeft(line[eqIdx+1:], " \t")
		val, err := parseDotEnvValue(rawVal, lineNum)
		if err != nil {
			return nil, err
		}

		values[key] = val
	}

	return values, nil
}

func loadDotEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read dotenv %q: %w", path, err)
	}
	parsed, err := ParseDotEnv(data)
	if err != nil {
		return nil, fmt.Errorf("parse dotenv %q: %w", path, err)
	}
	return parsed, nil
}

func isValidEnvKey(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		} else {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				return false
			}
		}
	}
	return true
}

func parseDotEnvValue(raw string, lineNum int) (string, error) {
	if raw == "" {
		return "", nil
	}

	quote := raw[0]
	if quote == '"' || quote == '\'' {
		return parseQuotedValue(raw, quote, lineNum)
	}

	// Unquoted value: strip inline comment only when preceded by whitespace.
	for i := 0; i < len(raw); i++ {
		if raw[i] == '#' && i > 0 && (raw[i-1] == ' ' || raw[i-1] == '\t') {
			raw = raw[:i]
			break
		}
	}
	return strings.TrimRight(raw, " \t"), nil
}

func parseQuotedValue(raw string, quote byte, lineNum int) (string, error) {
	var b strings.Builder
	closed := false
	restStart := 0

	for i := 1; i < len(raw); i++ {
		ch := raw[i]
		if quote == '"' && ch == '\\' {
			if i+1 >= len(raw) {
				return "", fmt.Errorf("dotenv line %d: dangling escape sequence", lineNum)
			}
			i++
			switch raw[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte('\\')
				b.WriteByte(raw[i])
			}
			continue
		}
		if ch == quote {
			closed = true
			restStart = i + 1
			break
		}
		b.WriteByte(ch)
	}

	if !closed {
		return "", fmt.Errorf("dotenv line %d: unterminated %q quote", lineNum, quote)
	}

	trailing := strings.TrimSpace(raw[restStart:])
	if trailing != "" && !strings.HasPrefix(trailing, "#") {
		return "", fmt.Errorf("dotenv line %d: unexpected trailing content %q", lineNum, trailing)
	}

	return b.String(), nil
}
