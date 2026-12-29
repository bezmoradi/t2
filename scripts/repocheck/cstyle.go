package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"regexp"
	"strings"
)

var (
	goDirective      = regexp.MustCompile(`^//go:(build|embed) \S.*$`)
	cBuildConstraint = regexp.MustCompile(`^//go:build \S.*$`)
	cgoLine          = regexp.MustCompile(`^(#include [<"][^<>"]+[>"]|#cgo [^:]*:.+)$`)
	cgoWarningOff    = regexp.MustCompile(`\s(-w|-Wno-\S+)(\s|$)`)
	commentInCgoLine = regexp.MustCompile(`(^|\s)(//|/\*)`)
	cWarningOff      = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*pragma\b(?:[^\\\n]|\\\n|\\.)*\b(diagnostic|system_header|warning)\b|\b_Pragma\b`)
	goModRequirement = regexp.MustCompile(`\S`)
)

type span struct {
	start, end int
}

func readGo(text string) []violation {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", text, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		if list, ok := errors.AsType[scanner.ErrorList](err); ok {
			panic(unreadable{list[0].Pos.Line, list[0].Msg})
		}
		panic(unreadable{1, err.Error()})
	}
	preamble := cgoPreamble(file)
	var found []violation
	for _, group := range file.Comments {
		for _, c := range group.List {
			at := files.PositionFor(c.Pos(), false)
			switch {
			case group == preamble:
				found = append(found, readCgoPreamble(c.Text, at.Line)...)
			case at.Column != 1 || !goDirective.MatchString(c.Text):
				found = append(found, violation{at.Line, comment})
			}
		}
	}
	return found
}

func cgoPreamble(file *ast.File) *ast.CommentGroup {
	for _, declaration := range file.Decls {
		imports, ok := declaration.(*ast.GenDecl)
		if !ok || imports.Tok != token.IMPORT || imports.Lparen.IsValid() {
			continue
		}
		if spec, ok := imports.Specs[0].(*ast.ImportSpec); ok && spec.Path.Value == `"C"` {
			return imports.Doc
		}
	}
	return nil
}

func readCgoPreamble(text string, firstLine int) []violation {
	content, isBlock := strings.CutPrefix(text, "/*")
	if isBlock {
		content = strings.TrimSuffix(content, "*/")
	} else {
		content = strings.TrimPrefix(content, "//")
	}
	lines := strings.Split(content, "\n")
	var found []violation
	for offset, line := range lines {
		line = strings.TrimSpace(line)
		isEdge := isBlock && (offset == 0 || offset == len(lines)-1)
		switch {
		case line == "" && isEdge:
		case !cgoLine.MatchString(line) || commentInCgoLine.MatchString(line):
			found = append(found, violation{firstLine + offset, comment})
		case strings.HasPrefix(line, "#cgo") && cgoWarningOff.MatchString(line):
			found = append(found, violation{firstLine + offset, suppression})
		}
	}
	return found
}

func readGoMod(text string) []violation {
	var found []violation
	for _, c := range cStyleComments(text, true) {
		requirement := text[strings.LastIndexByte(text[:c.start], '\n')+1 : c.start]
		if text[c.start:c.end] != "// indirect" || !goModRequirement.MatchString(requirement) {
			found = append(found, violation{lineAt(text, c.start), comment})
		}
	}
	return found
}

func readC(text string) []violation {
	var found []violation
	for _, c := range cStyleComments(text, false) {
		if !startsLine(text, c.start) || !cBuildConstraint.MatchString(text[c.start:c.end]) {
			found = append(found, violation{lineAt(text, c.start), comment})
		}
	}
	for _, match := range cWarningOff.FindAllStringIndex(text, -1) {
		found = append(found, violation{lineAt(text, match[0]), suppression})
	}
	return found
}

func cStyleComments(text string, isGoMod bool) []span {
	var comments []span
	position := 0
	for position < len(text) {
		character := text[position]
		switch {
		case startsWith(text, position, "//"):
			end := endOfLine(text, position)
			for !isGoMod && end < len(text) && text[end-1] == '\\' {
				end = endOfLine(text, end+1)
			}
			comments = append(comments, span{position, end})
			position = end
		case startsWith(text, position, "/*"):
			length := strings.Index(text[position+2:], "*/")
			if length < 0 {
				panic(unreadable{lineAt(text, position), "/* is never closed"})
			}
			end := position + 2 + length + 2
			comments = append(comments, span{position, end})
			position = end
		case isGoMod && character == '`':
			position = endOfQuoted(text, position, character, false)
		case character == '"' || character == '\'':
			position = endOfQuotedInC(text, position)
		default:
			position++
		}
	}
	return comments
}

func endOfQuotedInC(text string, start int) int {
	return endOfQuotedOnOneLine(text, start, true)
}
