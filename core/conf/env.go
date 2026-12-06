package conf

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

var envReference = regexp.MustCompile(`\$\$|\$\{[^{}]+\}|\$[a-zA-Z_][a-zA-Z0-9_]*`)

func expandEnv(content string) (string, error) {
	var err error
	expanded := envReference.ReplaceAllStringFunc(content, func(ref string) string {
		if ref == "$$" {
			return "$"
		}

		name := ref[1:]
		if ref[1] == '{' {
			name = ref[2 : len(ref)-1]
		}

		value, ok := os.LookupEnv(name)
		if !ok && err == nil {
			err = fmt.Errorf("environment variable %q is not set", name)
		}
		return value
	})
	return expanded, err
}

func expandConfigEnv(content, extension string) (string, error) {
	if !strings.ContainsRune(content, '$') {
		return content, nil
	}

	var out strings.Builder
	var err error
	start := 0
	keepComment := func(from, to int) {
		if err != nil {
			return
		}
		var expanded string
		expanded, err = expandEnv(content[start:from])
		out.WriteString(expanded)
		out.WriteString(content[from:to])
		start = to
	}

	switch extension {
	case ".yaml", ".yml":
		scanYAMLComments(content, keepComment)
	case ".json5", ".toml":
		scanConfigComments(content, extension, keepComment)
	}
	if err != nil {
		return "", err
	}
	if start == 0 {
		return expandEnv(content)
	}
	tail, err := expandEnv(content[start:])
	out.WriteString(tail)
	return out.String(), err
}

func scanConfigComments(content, extension string, comment func(int, int)) {
	toml := extension == ".toml"
	for i := 0; i < len(content); {
		rest := content[i:]
		switch {
		case rest[0] == '"' || rest[0] == '\'':
			i = configStringEnd(content, i, toml)
		case (toml && rest[0] == '#') || (!toml && strings.HasPrefix(rest, "//")):
			end, _ := configLineEnd(content, i, "\r\n")
			comment(i, end)
			i = end
		case !toml && strings.HasPrefix(rest, "/*"):
			end := len(content)
			if closeAt := strings.Index(rest[2:], "*/"); closeAt >= 0 {
				end = i + closeAt + 4
			}
			comment(i, end)
			i = end
		default:
			i++
		}
	}
}

func configStringEnd(content string, start int, toml bool) int {
	quote := content[start]
	width := 1
	if toml && start+2 < len(content) && content[start+1] == quote && content[start+2] == quote {
		width = 3
	}

	for i := start + width; i < len(content); i++ {
		switch {
		case content[i] == '\\' && (!toml || quote == '"'):
			i++
		case content[i] == quote:
			end := i + 1
			if width == 1 {
				return end
			}
			for end < len(content) && content[end] == quote {
				end++
			}
			if end-i >= width {
				return end
			}
			i = end - 1
		}
	}
	return len(content)
}

func configLineEnd(content string, start int, breaks string) (end, next int) {
	i := strings.IndexAny(content[start:], breaks)
	if i < 0 {
		return len(content), len(content)
	}

	end = start + i
	_, size := utf8.DecodeRuneInString(content[end:])
	next = end + size
	if content[end] == '\r' && next < len(content) && content[next] == '\n' {
		next++
	}
	return end, next
}
