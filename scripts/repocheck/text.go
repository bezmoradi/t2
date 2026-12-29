package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

var codeownersComment = regexp.MustCompile(`(^|\s)#`)

func lineAt(text string, position int) int {
	return strings.Count(text[:min(position, len(text))], "\n") + 1
}

func endOfLine(text string, position int) int {
	if position >= len(text) {
		return len(text)
	}
	if length := strings.IndexByte(text[position:], '\n'); length >= 0 {
		return position + length
	}
	return len(text)
}

func startsLine(text string, position int) bool {
	return position == 0 || text[position-1] == '\n'
}

func startsWith(text string, position int, prefix string) bool {
	return position <= len(text) && strings.HasPrefix(text[position:], prefix)
}

func endOfQuoted(text string, start int, quote byte, escapes bool) int {
	for position := start + 1; position < len(text); position++ {
		switch {
		case escapes && text[position] == '\\':
			position++
		case text[position] == quote:
			return position + 1
		}
	}
	panic(unreadable{lineAt(text, start), fmt.Sprintf("%c is never closed", quote)})
}

func endOfQuotedOnOneLine(text string, start int, escapes bool) int {
	end := endOfQuoted(text, start, text[start], escapes)
	for position := start + 1; position < end; position++ {
		if escapes && text[position] == '\\' {
			position++
		} else if text[position] == '\n' {
			panic(unreadable{lineAt(text, start), fmt.Sprintf("%c isn't closed on its line", text[start])})
		}
	}
	return end
}

func endOfTripleQuoted(text string, start int, escapes bool) int {
	quotes := strings.Repeat(text[start:start+1], 3)
	for position := start + 3; position < len(text); position++ {
		switch {
		case escapes && text[position] == '\\':
			position++
		case startsWith(text, position, quotes):
			return position + 3
		}
	}
	panic(unreadable{lineAt(text, start), quotes + " is never closed"})
}

func readGitignore(text string) []violation {
	var found []violation
	for number, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "#") {
			found = append(found, violation{number + 1, comment})
		}
	}
	return found
}

func readCodeowners(text string) []violation {
	var found []violation
	for number, line := range strings.Split(text, "\n") {
		if codeownersComment.MatchString(line) {
			found = append(found, violation{number + 1, comment})
		}
	}
	return found
}

func readJSON(text string) []violation {
	decoder := json.NewDecoder(strings.NewReader(text))
	var value any
	err := decoder.Decode(&value)
	if err == nil {
		if _, more := decoder.Token(); !errors.Is(more, io.EOF) {
			panic(unreadable{lineAt(text, int(decoder.InputOffset())), "not plain JSON: something follows the value"})
		}
		return nil
	}
	position := len(text)
	if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
		position = int(syntax.Offset)
	}
	panic(unreadable{lineAt(text, position), "not plain JSON: " + err.Error()})
}

func readTOML(text string) []violation {
	var found []violation
	position := 0
	for position < len(text) {
		character := text[position]
		switch {
		case character == '#':
			found = append(found, violation{lineAt(text, position), comment})
			position = endOfLine(text, position)
		case startsWith(text, position, `"""`), startsWith(text, position, "'''"):
			position = endOfTripleQuoted(text, position, character == '"')
			for startsWith(text, position, string(character)) {
				position++
			}
		case character == '"' || character == '\'':
			position = endOfQuotedOnOneLine(text, position, character == '"')
		default:
			position++
		}
	}
	return found
}
