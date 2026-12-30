package conf

import "strings"

// scanYAMLComments tracks quoted strings, flow collections, and indentation
// because a hash in a YAML scalar is not necessarily a comment.
func scanYAMLComments(content string, comment func(int, int)) {
	var quote byte
	flow := 0
	blockIndent := 0
	blockParent := -1
	plainParent := -1
	continuedPlain := false

	for start := 0; start < len(content); {
		end, next := configLineEnd(content, start, "\r\n\u0085\u2028\u2029")
		line := content[start:end]
		if start == 0 && strings.HasPrefix(line, "\ufeff") {
			start += len("\ufeff")
			line = line[len("\ufeff"):]
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == len(line) {
			start = next
			continue
		}

		if blockIndent != 0 {
			if indent >= blockIndent {
				start = next
				continue
			}
			blockIndent = 0
		} else if blockParent >= 0 {
			if indent > blockParent {
				blockIndent = indent
			}
			blockParent = -1
			if blockIndent != 0 {
				start = next
				continue
			}
		}

		plain := continuedPlain && (flow > 0 || indent > plainParent)
		parentIndent, nodeIndent := indent-1, indent
		if plain {
			parentIndent = plainParent
		}
		for i := indent; i < len(line); i++ {
			char := line[i]
			if quote != 0 {
				switch {
				case quote == '"' && char == '\\':
					i++
				case quote == '\'' && char == quote && i+1 < len(line) && line[i+1] == quote:
					i++
				case char == quote:
					quote = 0
				}
				continue
			}

			followedByBlank := i+1 == len(line) || yamlBlank(line[i+1])
			switch {
			case i == 0 && yamlDocumentIndicator(line):
				i = 2
				plain = false
			case yamlBlank(char):
			case char == '#' && (!plain || i == 0 || yamlBlank(line[i-1])):
				comment(start+i, end)
				plain = false
				i = len(line)
			case !plain && (char == '"' || char == '\''):
				nodeIndent, quote = i, char
			case (char == '[' || char == '{') && (!plain || flow > 0):
				flow++
				plain = false
			case (char == ']' || char == '}' || char == ',') && flow > 0:
				if char != ',' {
					flow--
				}
				plain = false
			case char == ':' && (followedByBlank || (flow > 0 && !plain)):
				parentIndent, plain = nodeIndent, false
			case !plain && (char == '-' || char == '?') && followedByBlank:
				parentIndent = i
			case !plain && (char == '|' || char == '>') && flow == 0:
				for i+1 < len(line) && !yamlBlank(line[i+1]) && line[i+1] != '#' {
					i++
					if line[i] >= '1' && line[i] <= '9' {
						blockIndent = max(0, parentIndent) + int(line[i]-'0')
					}
				}
				if blockIndent == 0 {
					blockParent = max(0, parentIndent)
				}
			case !plain && (char == '!' || char == '&' || char == '*'):
				for i+1 < len(line) && !yamlBlank(line[i+1]) &&
					(flow == 0 || !strings.ContainsRune(",[]{}", rune(line[i+1]))) {
					i++
				}
			case !plain:
				nodeIndent, plain = i, true
			}
		}
		continuedPlain, plainParent = plain, parentIndent
		start = next
	}
}

func yamlDocumentIndicator(line string) bool {
	return len(line) >= 3 && (line[:3] == "---" || line[:3] == "...") &&
		(len(line) == 3 || yamlBlank(line[3]))
}

func yamlBlank(char byte) bool {
	return char == ' ' || char == '\t'
}
