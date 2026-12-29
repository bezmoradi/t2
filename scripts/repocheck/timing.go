package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

var (
	readySigns        = []string{"Daemon Started", "X11 isn't used"}
	keyCommands       = []string{"hold-keys", "release-keys", "hold-right-ctrl-shift", "release-right-ctrl-shift", "hold-caps-lock-shift", "release-caps-lock-shift", "release-left-ctrl-shift-keycodes", "hold-keys-and-freeze-second-display"}
	actionsReadingT2  = []string{"desk.output", "desktop.text", "desktop.clipboard", "files.read"}
	commandsReadingT2 = []string{"engine-received", "microphone-processes", "recording-state", "saved-loudness"}
)

type specStep struct {
	ID           string
	Do           string
	As           string
	On           string
	With         struct{ Command string }
	Expect       map[string]any
	Eventually   any
	Consistently any
	Never        any
}

type specScenario struct {
	ID    string
	Steps []specStep
}

func checkTiming(folder string) error {
	files, err := jsonFilesIn(folder)
	if err != nil {
		return err
	}
	checked, found := 0, 0
	for _, file := range files {
		scenarios, err := scenariosIn(file)
		if err != nil {
			return err
		}
		for _, scenario := range scenarios {
			checked++
			for _, problem := range timingProblems(scenario) {
				found++
				fmt.Printf("proctor/specs/%s: %s step %s\n", strings.TrimSuffix(filepath.Base(file), ".json"), scenario.ID, problem)
			}
		}
	}
	if found > 0 {
		fmt.Printf("timing: %d steps depend on how fast the machine is\n", found)
		return errProblemsFound
	}
	fmt.Printf("timing: %d scenarios wait for t2 before they act or judge\n", checked)
	return nil
}

func scenariosIn(file string) ([]specScenario, error) {
	var parts map[string]any
	if err := readJSONFile(file, &parts); err != nil {
		return nil, err
	}
	if _, hasScenarios := parts["scenarios"]; !hasScenarios || len(parts) != 1 {
		return nil, fmt.Errorf("%s holds more or less than scenarios: teach this check to read it", filepath.Base(file))
	}
	var specification struct{ Scenarios []specScenario }
	if err := readJSONFile(file, &specification); err != nil {
		return nil, err
	}
	if len(specification.Scenarios) == 0 {
		return nil, fmt.Errorf("%s holds no scenario", filepath.Base(file))
	}
	for i, scenario := range specification.Scenarios {
		if scenario.ID == "" || len(scenario.Steps) == 0 {
			return nil, fmt.Errorf("%s: scenario %d has no id or no steps", filepath.Base(file), i+1)
		}
		for j, step := range scenario.Steps {
			if step.ID == "" || step.Do == "" {
				return nil, fmt.Errorf("%s: step %d of %s has no id or no do", filepath.Base(file), j+1, scenario.ID)
			}
			if step.startsT2() && step.As == "" {
				return nil, fmt.Errorf("%s: step %s of %s starts t2 without a name in as", filepath.Base(file), step.ID, scenario.ID)
			}
		}
	}
	return specification.Scenarios, nil
}

func timingProblems(scenario specScenario) []string {
	var problems []string
	notReady := map[string]bool{}
	unansweredAct := ""
	for _, step := range scenario.Steps {
		signals := step.Do == "desk.signal"
		switch {
		case step.startsT2():
			notReady[step.As] = true
		case signals && notReady[step.On], step.sendsKeys() && len(notReady) > 0:
			problems = append(problems, fmt.Sprintf("%s acts before t2 said it is ready: wait for %q first", step.ID, readySigns))
		}
		if step.waitsForReadySign() {
			delete(notReady, step.On)
		}
		switch {
		case step.Eventually != nil:
			unansweredAct = ""
		case unansweredAct == "":
		case step.expectsNothing():
			problems = append(problems, fmt.Sprintf("%s looks for nothing right after %s: wait first for a sign that the moment has passed", step.ID, unansweredAct))
		case step.readsT2() && !step.hasWindow():
			problems = append(problems, fmt.Sprintf("%s looks once right after %s: use eventually", step.ID, unansweredAct))
		}
		if step.sendsKeys() || signals {
			unansweredAct = step.ID
		}
	}
	return problems
}

func (s specStep) startsT2() bool {
	program, _, _ := strings.Cut(s.With.Command, "-")
	return s.Do == "desk.start" && program == "t2"
}

func (s specStep) sendsKeys() bool {
	return s.Do == "desktop.keys" || slices.Contains(keyCommands, s.With.Command)
}

func (s specStep) readsT2() bool {
	return slices.Contains(actionsReadingT2, s.Do) || slices.Contains(commandsReadingT2, s.With.Command)
}

func (s specStep) hasWindow() bool {
	return s.Eventually != nil || s.Consistently != nil || s.Never != nil
}

func (s specStep) waitsForReadySign() bool {
	return s.Eventually != nil && s.Do == "desk.output" && mentions(s.Expect, readySigns)
}

func (s specStep) expectsNothing() bool {
	if s.Never != nil {
		return true
	}
	equal, _ := s.Expect["equal"].(map[string]any)
	excludes, _ := s.Expect["excludes"].(map[string]any)
	if len(excludes) > 0 {
		return s.Consistently != nil
	}
	for _, expected := range equal {
		if expected == 0.0 || expected == false || expected == "" {
			return s.Consistently != nil
		}
	}
	return false
}

func mentions(value any, texts []string) bool {
	switch value := value.(type) {
	case string:
		return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(value, text) })
	case []any:
		return slices.ContainsFunc(value, func(item any) bool { return mentions(item, texts) })
	case map[string]any:
		for _, item := range value {
			if mentions(item, texts) {
				return true
			}
		}
	}
	return false
}
