package main

import (
	"regexp"
	"strings"
)

const heredocPattern = `<<(-?)[ \t]*((?:'[^'\n]*'|"[^"\n]*"|\\.|[^\s'"\\;&|<>()])+)`

var (
	heredocHere          = regexp.MustCompile(`^` + heredocPattern)
	quotesInDelimiter    = strings.NewReplacer("'", "", `"`, "", `\`, "")
	shellCommandStarters = map[string]bool{
		"then": true, "do": true, "else": true, "elif": true, "if": true, "while": true, "until": true, "!": true, "{": true, "time": true,
	}
)

type heredoc struct {
	delimiter  string
	stripsTabs bool
	expands    bool
}

type shell struct {
	text     string
	comments []int
	heredocs []heredoc
}

func readShell(text string) []violation {
	var found []violation
	for _, line := range shellCommentLines(text, 1) {
		if line > 1 || !strings.HasPrefix(text, "#!") {
			found = append(found, violation{line, comment})
		}
	}
	return found
}

func shellCommentLines(text string, firstLine int) []int {
	defer func() {
		switch problem := recover().(type) {
		case nil:
		case unreadable:
			problem.line += firstLine - 1
			panic(problem)
		default:
			panic(problem)
		}
	}()
	script := shell{text: text}
	script.commands(0, 0)
	lines := make([]int, 0, len(script.comments))
	for _, position := range script.comments {
		lines = append(lines, firstLine+lineAt(text, position)-1)
	}
	return lines
}

func (s *shell) neverClosed(start int, what string) unreadable {
	return unreadable{lineAt(s.text, start), what + " is never closed"}
}

func (s *shell) commands(start int, closer byte) int {
	text := s.text
	position := start
	word := ""
	wordOpen := false
	expectsCommand := true
	var open []string
	innermostIs := func(construct string) bool {
		return len(open) > 0 && open[len(open)-1] == construct
	}
	for position < len(text) {
		character := text[position]
		switch {
		case startsWith(text, position, "\\\n"):
			position += 2
			continue
		case character == '#' && !wordOpen:
			s.comments = append(s.comments, position)
			position = endOfLine(text, position)
			continue
		case character == '`' && closer == '`':
			return position + 1
		case strings.IndexByte(" \t\n;&|()<>", character) < 0:
			wordOpen = true
			end := min(s.wordPart(position), len(text))
			word += text[position:end]
			position = end
			continue
		}
		if wordOpen {
			if expectsCommand && word == "case" {
				open = append(open, "case")
			} else if expectsCommand && word == "esac" && innermostIs("case") {
				open = open[:len(open)-1]
			}
			expectsCommand = expectsCommand && shellCommandStarters[word]
		}
		word = ""
		wordOpen = false
		if strings.IndexByte("\n;&|()", character) >= 0 {
			expectsCommand = true
		}
		switch {
		case character == '\n':
			position = s.heredocBodies(position + 1)
		case startsWith(text, position, "(("):
			if end, isArithmetic := s.arithmetic(position); isArithmetic {
				position = end
			} else {
				open = append(open, "(")
				position++
			}
		case character == '(':
			open = append(open, "(")
			position++
		case character == ')':
			if innermostIs("(") {
				open = open[:len(open)-1]
			} else if closer == ')' && len(open) == 0 {
				return position + 1
			}
			position++
		case startsWith(text, position, "<<<"):
			position += 3
		case startsWith(text, position, "<<"):
			position = s.heredocStart(position)
		default:
			position++
		}
	}
	if closer != 0 {
		panic(s.neverClosed(start-1, "a command substitution"))
	}
	if len(s.heredocs) > 0 {
		panic(s.neverClosed(len(text), "a here-document"))
	}
	return position
}

func (s *shell) wordPart(position int) int {
	switch character := s.text[position]; {
	case character == '\\':
		return position + 2
	case character == '\'':
		return endOfQuoted(s.text, position, '\'', false)
	case startsWith(s.text, position, "$'"):
		return endOfQuoted(s.text, position+1, '\'', true)
	case character == '"':
		return s.doubleQuoted(position)
	}
	return s.afterExpansion(position, false)
}

func (s *shell) afterExpansion(position int, quoted bool) int {
	if startsWith(s.text, position, "$((") {
		if end, isArithmetic := s.arithmetic(position + 1); isArithmetic {
			return end
		}
	}
	switch {
	case startsWith(s.text, position, "$("):
		return s.commands(position+2, ')')
	case startsWith(s.text, position, "${"):
		return s.parameter(position, quoted)
	case s.text[position] == '`':
		return s.commands(position+1, '`')
	}
	return position + 1
}

func (s *shell) doubleQuoted(start int) int {
	position := start + 1
	for position < len(s.text) {
		switch s.text[position] {
		case '"':
			return position + 1
		case '\\':
			position += 2
		default:
			position = s.afterExpansion(position, true)
		}
	}
	panic(s.neverClosed(start, `"`))
}

func (s *shell) parameter(start int, quoted bool) int {
	position := start + 2
	for position < len(s.text) {
		switch {
		case s.text[position] == '}':
			return position + 1
		case quoted && s.text[position] == '\'':
			position++
		default:
			position = s.wordPart(position)
		}
	}
	panic(s.neverClosed(start, "${"))
}

func (s *shell) arithmetic(start int) (end int, isArithmetic bool) {
	position := start + 2
	depth := 0
	for position < len(s.text) {
		switch character := s.text[position]; {
		case character == '(':
			depth++
		case character == ')' && depth > 0:
			depth--
		case character == ')':
			return position + 2, startsWith(s.text, position, "))")
		}
		position = s.afterExpansion(position, true)
	}
	return 0, false
}

func (s *shell) heredocStart(position int) int {
	match := heredocHere.FindStringSubmatch(s.text[position:])
	if match == nil {
		panic(unreadable{lineAt(s.text, position), "<< has no delimiter"})
	}
	s.heredocs = append(s.heredocs, newHeredoc(match[1], match[2]))
	return position + len(match[0])
}

func newHeredoc(dash, word string) heredoc {
	delimiter := quotesInDelimiter.Replace(word)
	return heredoc{delimiter: delimiter, stripsTabs: dash != "", expands: delimiter == word}
}

func (h heredoc) endsAt(line string) bool {
	if h.stripsTabs {
		line = strings.TrimLeft(line, "\t")
	}
	return line == h.delimiter
}

func (s *shell) heredocBodies(position int) int {
	pending := s.heredocs
	s.heredocs = nil
	for _, document := range pending {
		start := position
		for {
			if position >= len(s.text) {
				panic(s.neverClosed(start-1, "the here-document "+document.delimiter))
			}
			end := endOfLine(s.text, position)
			if document.endsAt(s.text[position:end]) {
				break
			}
			position = end + 1
		}
		if document.expands {
			s.expandedBody(start, position)
		}
		position = min(endOfLine(s.text, position)+1, len(s.text))
	}
	return position
}

func (s *shell) expandedBody(position, end int) {
	for position < end {
		if s.text[position] == '\\' {
			position += 2
		} else {
			position = s.afterExpansion(position, true)
		}
	}
}
