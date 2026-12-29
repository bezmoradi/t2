package main

import (
	"regexp"
	"strings"
)

var (
	pythonWord         = regexp.MustCompile(`^[\p{L}\p{N}\p{M}_]+`)
	pythonStringPrefix = regexp.MustCompile(`(?i)^([rubft]|[bft]r|r[bft])$`)
	pythonBlockOpeners = map[string]bool{
		"async": true, "case": true, "class": true, "def": true, "elif": true, "else": true, "except": true, "finally": true,
		"for": true, "if": true, "match": true, "try": true, "while": true, "with": true,
	}
)

type pythonStatement struct {
	stringAt    int
	hasString   bool
	hasMore     bool
	opensABlock bool
}

type python struct {
	text      string
	found     []violation
	depth     int
	statement pythonStatement
}

func readPython(text string) []violation {
	source := python{text: text}
	source.scan()
	return source.found
}

func (p *python) scan() {
	position := 0
	for position < len(p.text) {
		character := p.text[position]
		switch {
		case startsWith(p.text, position, "\\\n"):
			position += 2
		case character == '#':
			if position != 0 || !strings.HasPrefix(p.text, "#!") {
				p.addComment(position)
			}
			position = endOfLine(p.text, position)
		case character == '\n' || character == ';':
			if p.depth == 0 {
				p.endStatement()
			}
			position++
		case strings.IndexByte(" \t\f", character) >= 0:
			position++
		case character == '"' || character == '\'':
			position = p.stringLiteral(position, "")
		case character == ':' && p.depth == 0 && p.statement.opensABlock:
			p.statement = pythonStatement{}
			position++
		case strings.IndexByte("()[]{}", character) >= 0:
			p.bracket(position)
			position++
		default:
			position = p.wordOrOperator(position)
		}
	}
	if p.depth > 0 {
		panic(unreadable{lineAt(p.text, len(p.text)), "a bracket is never closed"})
	}
	p.endStatement()
}

func (p *python) addComment(position int) {
	p.found = append(p.found, violation{lineAt(p.text, position), comment})
}

func (p *python) endStatement() {
	if p.statement.hasString && !p.statement.hasMore {
		p.found = append(p.found, violation{lineAt(p.text, p.statement.stringAt), unusedString})
	}
	p.statement = pythonStatement{}
}

func (p *python) bracket(position int) {
	character := p.text[position]
	if strings.IndexByte("([{", character) >= 0 {
		p.depth++
	} else {
		p.depth--
	}
	if p.depth < 0 {
		panic(unreadable{lineAt(p.text, position), "a bracket is closed that was never opened"})
	}
	if character != '(' && character != ')' {
		p.statement.hasMore = true
	}
}

func (p *python) wordOrOperator(position int) int {
	word := pythonWord.FindString(p.text[position:])
	end := position + max(len(word), 1)
	if end < len(p.text) && (p.text[end] == '"' || p.text[end] == '\'') && pythonStringPrefix.MatchString(word) {
		return p.stringLiteral(end, word)
	}
	if !p.statement.hasMore && !p.statement.hasString {
		p.statement.opensABlock = pythonBlockOpeners[word]
	}
	p.statement.hasMore = true
	return end
}

func (p *python) stringLiteral(start int, prefix string) int {
	if !p.statement.hasString {
		p.statement.hasString = true
		p.statement.stringAt = start
	}
	if strings.ContainsAny(prefix, "fFtT") {
		return p.formattedString(start)
	}
	return p.plainString(start)
}

func (p *python) plainString(start int) int {
	quote := p.text[start]
	if startsWith(p.text, start, strings.Repeat(string(quote), 3)) {
		return endOfTripleQuoted(p.text, start, true)
	}
	return endOfQuotedOnOneLine(p.text, start, true)
}

func (p *python) formattedString(start int) int {
	quotes := p.text[start : start+1]
	isTriple := startsWith(p.text, start, strings.Repeat(quotes, 3))
	if isTriple {
		quotes = strings.Repeat(quotes, 3)
	}
	position := start + len(quotes)
	for position < len(p.text) {
		switch {
		case startsWith(p.text, position, quotes):
			return position + len(quotes)
		case p.text[position] == '\n' && !isTriple:
			panic(unreadable{lineAt(p.text, start), quotes + " isn't closed on its line"})
		case p.text[position] == '\\' && !startsWith(p.text, position, `\{`) && !startsWith(p.text, position, `\}`):
			position += 2
		case startsWith(p.text, position, "{{"):
			position += 2
		case p.text[position] == '{':
			position = p.replacementField(position)
		default:
			position++
		}
	}
	panic(unreadable{lineAt(p.text, start), quotes + " is never closed"})
}

func (p *python) replacementField(start int) int {
	depth := 0
	inFormat := false
	position := start + 1
	for position < len(p.text) {
		character := p.text[position]
		switch {
		case character == '}' && depth == 0:
			return position + 1
		case inFormat && character == '{':
			position = p.replacementField(position)
		case inFormat:
			position++
		case character == '#':
			p.addComment(position)
			position = endOfLine(p.text, position)
		case character == '"' || character == '\'':
			position = p.nestedString(position)
		case strings.IndexByte("([{", character) >= 0:
			depth++
			position++
		case strings.IndexByte(")]}", character) >= 0:
			depth--
			position++
		case character == ':' && depth == 0:
			inFormat = true
			position++
		default:
			position++
		}
	}
	panic(unreadable{lineAt(p.text, start), "{ is never closed"})
}

func (p *python) nestedString(position int) int {
	letters := position
	for letters > 0 && strings.IndexByte("rRuUbBfFtT", p.text[letters-1]) >= 0 {
		letters--
	}
	if strings.ContainsAny(p.text[letters:position], "fFtT") && pythonStringPrefix.MatchString(p.text[letters:position]) {
		return p.formattedString(position)
	}
	return p.plainString(position)
}
