package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	comment         = "comment"
	suppression     = "suppressed warning"
	unusedString    = "docstring or unused string"
	unknownFileType = "unknown file type: teach scripts/repocheck to read it"
)

type violation struct {
	line    int
	problem string
}

type unreadable struct {
	line   int
	reason string
}

func (u unreadable) Error() string {
	return fmt.Sprintf("line %d: %s", u.line, u.reason)
}

type reader func(text string) []violation

func hasNoCommentSyntax(string) []violation { return nil }

var readersByName = map[string]reader{
	".gitignore": readGitignore,
	"CODEOWNERS": readCodeowners,
	"Dockerfile": readDockerfile,
	"LICENSE":    hasNoCommentSyntax,
	"go.mod":     readGoMod,
	"go.sum":     hasNoCommentSyntax,
}

var readersBySuffix = map[string]reader{
	".c":    readC,
	".go":   readGo,
	".h":    readC,
	".json": readJSON,
	".m":    readC,
	".md":   hasNoCommentSyntax,
	".py":   readPython,
	".sh":   readShell,
	".toml": readTOML,
	".yaml": readYAML,
	".yml":  readYAML,
}

var readersByInterpreter = map[string]reader{
	"bash":    readShell,
	"python3": readPython,
	"sh":      readShell,
}

var binarySuffixes = []string{".wav"}

func checkComments() error {
	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if err := os.Chdir(strings.TrimSuffix(top, "\n")); err != nil {
		return err
	}
	files, err := filesToCheck()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("found no files to check")
	}
	count := 0
	for _, file := range files {
		violations, err := violationsIn(file)
		if err != nil {
			return err
		}
		for _, v := range violations {
			fmt.Printf("%s:%d: %s\n", file, v.line, v.problem)
		}
		count += len(violations)
	}
	if count > 0 {
		fmt.Printf("comments: %d violation(s) in %d files; AGENTS.md says what is allowed\n", count, len(files))
		return errProblemsFound
	}
	fmt.Printf("comments: %d files hold no comment and no suppressed warning\n", len(files))
	return nil
}

func git(arguments ...string) (string, error) {
	command := exec.Command("git", arguments...)
	command.Stderr = os.Stderr
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(arguments, " "), err)
	}
	return string(output), nil
}

func filesToCheck() ([]string, error) {
	present, err := git("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	deleted, err := git("ls-files", "-z", "--deleted")
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for file := range strings.SplitSeq(present, "\x00") {
		files[file] = true
	}
	for file := range strings.SplitSeq(deleted, "\x00") {
		delete(files, file)
	}
	return slices.Sorted(maps.Keys(files)), nil
}

func violationsIn(file string) ([]violation, error) {
	info, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if info.Mode()&fs.ModeSymlink != 0 || info.IsDir() {
		return []violation{{1, "unknown file type: a symbolic link or submodule"}}, nil
	}
	if slices.Contains(binarySuffixes, filepath.Ext(file)) {
		return nil, nil
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	read := readerFor(file, content)
	if read == nil {
		return []violation{{1, unknownFileType}}, nil
	}
	if !utf8.Valid(content) {
		return []violation{{lineOfInvalidText(content), "not UTF-8 text"}}, nil
	}
	return readAll(read, strings.ReplaceAll(string(content), "\r\n", "\n")), nil
}

func readerFor(file string, content []byte) reader {
	name := path.Base(filepath.ToSlash(file))
	if read, known := readersByName[name]; known {
		return read
	}
	if suffix := path.Ext(name); suffix != "" {
		return readersBySuffix[suffix]
	}
	firstLine, _, _ := bytes.Cut(content, []byte("\n"))
	interpreter, isScript := strings.CutPrefix(string(firstLine), "#!")
	words := strings.Fields(interpreter)
	if !isScript || len(words) == 0 {
		return nil
	}
	program := words[0]
	if path.Base(program) == "env" && len(words) == 2 {
		program = words[1]
	}
	return readersByInterpreter[path.Base(program)]
}

func lineOfInvalidText(content []byte) int {
	line := 1
	for len(content) > 0 {
		character, size := utf8.DecodeRune(content)
		if character == utf8.RuneError && size == 1 {
			break
		}
		if character == '\n' {
			line++
		}
		content = content[size:]
	}
	return line
}

func readAll(read reader, text string) (violations []violation) {
	defer func() {
		switch problem := recover().(type) {
		case nil:
		case unreadable:
			violations = []violation{{problem.line, "can't be read: " + problem.reason}}
		default:
			panic(problem)
		}
	}()
	violations = read(text)
	slices.SortFunc(violations, func(a, b violation) int {
		return cmp.Or(cmp.Compare(a.line, b.line), cmp.Compare(a.problem, b.problem))
	})
	return slices.Compact(violations)
}
