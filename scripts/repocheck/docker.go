package main

import (
	"regexp"
	"strings"
)

var (
	dockerShell          = regexp.MustCompile(`(?i)^\s*(ONBUILD\s+)?(RUN|CMD|ENTRYPOINT|HEALTHCHECK)\b`)
	dockerHeredocScript  = regexp.MustCompile(`(?i)^\s*(ONBUILD\s+)?RUN\s+(--\S+\s+)*<<`)
	dockerHeredoc        = regexp.MustCompile(`(?i)^\s*(ONBUILD\s+)?(RUN|COPY|ADD)\b`)
	hereStringOrDocument = regexp.MustCompile(`<<<|` + heredocPattern)
)

func readDockerfile(text string) []violation {
	lines := strings.Split(text, "\n")
	var found []violation
	addShellComments := func(script string, firstLine int) {
		for _, line := range shellCommentLines(script, firstLine) {
			found = append(found, violation{line, comment})
		}
	}
	var instruction []string
	index := 0
	for index < len(lines) {
		line := strings.TrimRight(lines[index], " \t\r\f\v")
		index++
		isComment := strings.HasPrefix(strings.TrimSpace(line), "#")
		if isComment {
			found = append(found, violation{index, comment})
		}
		if isComment || line == "" {
			if len(instruction) > 0 {
				instruction = append(instruction, `\`)
			}
			if index < len(lines) {
				continue
			}
		} else {
			instruction = append(instruction, line)
		}
		if strings.HasSuffix(line, `\`) && index < len(lines) {
			continue
		}
		firstLine := index - len(instruction) + 1
		script := strings.Join(instruction, "\n")
		instruction = nil
		bodyStart := index
		if dockerHeredoc.MatchString(script) {
			index = endOfDockerHeredocs(script, lines, index)
		}
		body := strings.Join(lines[bodyStart:index], "\n")
		if dockerShell.MatchString(script) {
			addShellComments(script+"\n"+body, firstLine)
		}
		if dockerHeredocScript.MatchString(script) {
			addShellComments(body, bodyStart+1)
		}
	}
	return found
}

func endOfDockerHeredocs(script string, lines []string, index int) int {
	start := index
	for _, match := range hereStringOrDocument.FindAllStringSubmatch(script, -1) {
		if match[0] == "<<<" {
			continue
		}
		document := newHeredoc(match[1], match[2])
		for index < len(lines) && !document.endsAt(lines[index]) {
			index++
		}
		if index == len(lines) {
			panic(unreadable{start, "the here-document " + document.delimiter + " is never closed"})
		}
		index++
	}
	return index
}
