package main

import (
	"errors"
	"fmt"
	"os"
)

const usage = `usage: go run ./scripts/repocheck COMMAND
  comments                      no tracked or new file holds a comment or a suppressed warning
  required WORKFLOWS RULESET    pull requests report exactly the checks the ruleset requires; WORKFLOWS is a folder of workflows as JSON
  timing SPECIFICATIONS         no scenario depends on how fast the machine is; SPECIFICATIONS is a folder of specifications as JSON
  macho PROGRAM                 print a Mac program's processor, libraries and oldest macOS`

var errProblemsFound = errors.New("problems found")

func main() {
	err := run(os.Args[1:])
	switch {
	case errors.Is(err, errProblemsFound):
		os.Exit(1)
	case err != nil:
		fmt.Fprintf(os.Stderr, "repocheck: %v\n", err)
		os.Exit(2)
	}
}

func run(arguments []string) error {
	command := ""
	if len(arguments) > 0 {
		command = arguments[0]
	}
	switch {
	case command == "comments" && len(arguments) == 1:
		return checkComments()
	case command == "required" && len(arguments) == 3:
		return checkRequired(arguments[1], arguments[2])
	case command == "timing" && len(arguments) == 2:
		return checkTiming(arguments[1])
	case command == "macho" && len(arguments) == 2:
		return printMachoFacts(arguments[1])
	}
	return errors.New(usage)
}
