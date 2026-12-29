package main

import (
	"regexp"
	"strings"
)

var (
	blockScalarHeader  = regexp.MustCompile(`^[|>](?:[-+]?([1-9])?|([1-9])[-+])(\s|$)`)
	workflowExpression = regexp.MustCompile(`(?s)\$\{\{.*?\}\}`)
	notANewline        = regexp.MustCompile(`[^\n]`)
	yamlEscape         = regexp.MustCompile(`\\(.)`)
)

type runScript struct {
	firstLine int
	text      string
}

type yamlNode struct {
	parent      int
	key         string
	start       int
	expected    bool
	inPlain     bool
	afterQuoted bool
}

type yamlDocument struct {
	text         string
	commentLines []int
	runScripts   []runScript
}

func readYAML(text string) []violation {
	document := yamlDocument{text: text}
	document.scan()
	var found []violation
	for _, line := range document.commentLines {
		found = append(found, violation{line, comment})
	}
	for _, script := range document.runScripts {
		withoutExpressions := workflowExpression.ReplaceAllStringFunc(script.text, func(expression string) string {
			return notANewline.ReplaceAllString(expression, "x")
		})
		for _, line := range shellCommentLines(withoutExpressions, script.firstLine) {
			found = append(found, violation{line, comment})
		}
	}
	return found
}

func (d *yamlDocument) column(position int) int {
	return position - strings.LastIndexByte(d.text[:position], '\n') - 1
}

func (d *yamlDocument) scan() {
	text := d.text
	node := yamlNode{parent: -1, expected: true}
	depth := 0
	position := 0
	for position < len(text) {
		if startsLine(text, position) {
			line := text[position:endOfLine(text, position)]
			indent := len(line) - len(strings.TrimLeft(line, " "))
			content := position + indent
			if depth == 0 && content < len(text) && text[content] != '\n' && text[content] != '#' {
				if isDocumentMarker(line) {
					node = yamlNode{parent: -1, expected: true, key: node.key, start: node.start, afterQuoted: node.afterQuoted}
					position += 3
					continue
				}
				if !node.inPlain || indent <= node.parent {
					node.expected, node.inPlain = true, false
					if indent <= node.parent {
						node.parent = indent - 1
						node.key = ""
					}
				}
			}
			if indent > 0 {
				position = content
				continue
			}
		}
		character := text[position]
		if character == '#' && (startsLine(text, position) || strings.IndexByte(" \t", text[position-1]) >= 0) {
			d.commentLines = append(d.commentLines, lineAt(text, position))
			node.inPlain = false
			position = endOfLine(text, position)
			continue
		}
		spaceFollows := position+1 == len(text) || strings.IndexByte(" \t\n", text[position+1]) >= 0
		endsKey := spaceFollows || depth > 0 && (node.afterQuoted || strings.IndexByte(",[]{}", text[position+1]) >= 0)
		switch {
		case strings.IndexByte(" \t\n", character) >= 0:
			position++
		case depth > 0 && (character == ']' || character == '}'):
			depth--
			node.expected, node.inPlain, node.afterQuoted = false, false, true
			position++
		case depth > 0 && character == ',':
			node.expected, node.inPlain, node.afterQuoted, node.key = true, false, false, ""
			position++
		case character == ':' && endsKey:
			if !node.expected {
				node.key = strings.Trim(strings.TrimSpace(text[node.start:position]), `'"`)
				if depth == 0 {
					node.parent = d.column(node.start)
				}
			}
			node.expected, node.inPlain, node.afterQuoted = true, false, false
			position++
		case !node.expected:
			position++
		case character == '"' || character == '\'':
			node.start = position
			position = d.quoted(position, node.key)
			node.expected, node.inPlain, node.afterQuoted = false, false, true
		case character == '[' || character == '{':
			depth++
			node.key = ""
			position++
		case (character == '-' || character == '?') && spaceFollows:
			node.parent = d.column(position)
			node.key = ""
			position++
		case character == '&' || character == '!':
			length := strings.IndexAny(text[position:], " \t\n")
			if length < 0 {
				length = len(text) - position
			}
			position += length
		case depth == 0 && (character == '|' || character == '>'):
			position = d.blockScalar(position, node.parent, node.key)
			node.expected, node.inPlain, node.afterQuoted, node.key = true, false, false, ""
		default:
			node.start = position
			node.expected, node.inPlain, node.afterQuoted = false, true, false
			position++
		}
	}
	if depth > 0 {
		panic(unreadable{lineAt(text, len(text)), "[ or { is never closed"})
	}
}

func isDocumentMarker(line string) bool {
	return (strings.HasPrefix(line, "---") || strings.HasPrefix(line, "...")) && (len(line) == 3 || line[3] == ' ')
}

func (d *yamlDocument) quoted(start int, key string) int {
	quote := d.text[start]
	isDouble := quote == '"'
	end := endOfQuoted(d.text, start, quote, isDouble)
	for !isDouble && startsWith(d.text, end, "'") {
		end = endOfQuoted(d.text, end, quote, false)
	}
	if key == "run" {
		value := d.text[start+1 : end-1]
		if isDouble {
			value = yamlEscape.ReplaceAllStringFunc(value, unescapeYAML)
		} else {
			value = strings.ReplaceAll(value, "''", "'")
		}
		d.runScripts = append(d.runScripts, runScript{lineAt(d.text, start), value})
	}
	return end
}

func unescapeYAML(escape string) string {
	switch escape {
	case `\n`:
		return "\n"
	case `\t`:
		return "\t"
	}
	return escape[1:]
}

func (d *yamlDocument) blockScalar(start, parent int, key string) int {
	text := d.text
	header := blockScalarHeader.FindStringSubmatch(text[start:])
	if header == nil {
		panic(unreadable{lineAt(text, start), "the block scalar's header is malformed"})
	}
	headerEnd := endOfLine(text, start)
	afterHeader := min(start+len(header[0])-len(header[3]), headerEnd)
	if strings.HasPrefix(strings.TrimSpace(text[afterHeader:headerEnd]), "#") {
		d.commentLines = append(d.commentLines, lineAt(text, start))
	}
	indent := -1
	if digit := header[1] + header[2]; digit != "" {
		indent = max(parent, 0) + int(digit[0]-'0')
	}
	position := headerEnd + 1
	var body []string
	for position < len(text) {
		end := endOfLine(text, position)
		line := text[position:end]
		if strings.Trim(line, " ") != "" {
			spaces := len(line) - len(strings.TrimLeft(line, " "))
			if indent < 0 {
				indent = max(spaces, parent+1)
			}
			if spaces < indent {
				break
			}
		}
		if indent < 0 {
			body = append(body, "")
		} else {
			body = append(body, line[min(indent, len(line)):])
		}
		position = end + 1
	}
	if key == "run" {
		d.runScripts = append(d.runScripts, runScript{lineAt(text, start) + 1, strings.Join(body, "\n")})
	}
	return min(position, len(text))
}
