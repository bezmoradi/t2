package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	rulesetFile     = ".github/rulesets/main.json"
	workflowsFolder = ".github/workflows/"
	mainBranch      = "main"
	githubActionsID = 15368
)

var (
	pullRequestEvents = []string{"pull_request", "pull_request_target"}
	neededTypes       = []string{"opened", "synchronize", "reopened"}
	alwaysRuns        = regexp.MustCompile(`^\s*(\$\{\{\s*always\(\)\s*\}\}|always\(\))\s*$`)
)

type ruleset struct {
	Rules []struct {
		Type       string
		Parameters struct {
			Checks []struct {
				Context       string
				IntegrationID int `json:"integration_id"`
			} `json:"required_status_checks"`
		}
	}
}

type oneOrMore []string

func (list *oneOrMore) UnmarshalJSON(content []byte) error {
	var one string
	if json.Unmarshal(content, &one) == nil {
		*list = oneOrMore{one}
		return nil
	}
	return json.Unmarshal(content, (*[]string)(list))
}

type condition string

func (c *condition) UnmarshalJSON(content []byte) error {
	var text string
	if json.Unmarshal(content, &text) != nil {
		text = string(content)
	}
	*c = condition(text)
	return nil
}

type eventFilters struct {
	Paths          *oneOrMore
	PathsIgnore    *oneOrMore `json:"paths-ignore"`
	Branches       *oneOrMore
	BranchesIgnore *oneOrMore `json:"branches-ignore"`
	Types          *oneOrMore
}

func (f *eventFilters) UnmarshalJSON(content []byte) error {
	type plain eventFilters
	if err := refuseEmptyFields(content); err != nil {
		return err
	}
	return json.Unmarshal(content, (*plain)(f))
}

func refuseEmptyFields(content []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(content, &fields); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if string(fields[name]) == "null" {
			return fmt.Errorf("%q has no value", name)
		}
	}
	return nil
}

type workflowTriggers map[string]json.RawMessage

func (t *workflowTriggers) UnmarshalJSON(content []byte) error {
	var events oneOrMore
	if json.Unmarshal(content, &events) != nil {
		return json.Unmarshal(content, (*map[string]json.RawMessage)(t))
	}
	*t = workflowTriggers{}
	for _, event := range events {
		(*t)[event] = json.RawMessage("null")
	}
	return nil
}

type workflowJob struct {
	Name     string
	If       *condition
	Needs    oneOrMore
	Uses     string
	Strategy json.RawMessage
}

func (j *workflowJob) UnmarshalJSON(content []byte) error {
	type plain workflowJob
	if string(content) == "null" {
		return errors.New("a job is empty")
	}
	if err := refuseEmptyFields(content); err != nil {
		return err
	}
	return json.Unmarshal(content, (*plain)(j))
}

type workflow struct {
	On   workflowTriggers
	Jobs map[string]workflowJob
}

type requiredCheck struct {
	required map[string]bool
	reported map[string]string
	problems []string
}

func checkRequired(folder, rulesetPath string) error {
	required, err := requiredNames(rulesetPath)
	if err != nil {
		return err
	}
	files, err := jsonFilesIn(folder)
	if err != nil {
		return err
	}
	check := requiredCheck{required: required, reported: map[string]string{}}
	for _, file := range files {
		var content workflow
		if err := readJSONFile(file, &content); err != nil {
			return err
		}
		name := workflowsFolder + strings.TrimSuffix(filepath.Base(file), ".json")
		if err := check.workflow(name, content); err != nil {
			return fmt.Errorf("can't read %s: %w", name, err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(required)) {
		if check.reported[name] == "" {
			check.report("%s: %q is required, but no job that runs on pull requests has that name, so every pull request would wait for it forever.", rulesetFile, name)
		}
	}
	if len(check.problems) > 0 {
		fmt.Println(strings.Join(check.problems, "\n"))
		fmt.Printf("Required checks: %d problem(s).\n", len(check.problems))
		return errProblemsFound
	}
	fmt.Printf("Required checks: the %d checks that pull requests report and the ones %s requires agree.\n", len(required), rulesetFile)
	return nil
}

func requiredNames(path string) (map[string]bool, error) {
	var rules ruleset
	if err := readJSONFile(path, &rules); err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, rule := range rules.Rules {
		if rule.Type != "required_status_checks" {
			continue
		}
		for _, check := range rule.Parameters.Checks {
			if check.IntegrationID != githubActionsID {
				return nil, fmt.Errorf("%s: %q isn't tied to GitHub Actions, whose integration_id is %d", path, check.Context, githubActionsID)
			}
			names[check.Context] = true
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s requires no check", path)
	}
	return names, nil
}

func (r *requiredCheck) report(format string, values ...any) {
	r.problems = append(r.problems, fmt.Sprintf(format, values...))
}

func (r *requiredCheck) workflow(file string, content workflow) error {
	if len(content.On) == 0 {
		return errors.New("it names no trigger")
	}
	var filters []eventFilters
	for _, event := range pullRequestEvents {
		trigger, runs := content.On[event]
		if !runs {
			continue
		}
		var filter eventFilters
		if err := json.Unmarshal(trigger, &filter); err != nil {
			return err
		}
		filters = append(filters, filter)
	}
	if len(filters) == 0 {
		return nil
	}
	if len(content.Jobs) == 0 {
		return errors.New("it has no jobs")
	}
	covered := r.coveredJobs(content.Jobs)
	for _, identifier := range slices.Sorted(maps.Keys(content.Jobs)) {
		r.job(file, identifier, content.Jobs[identifier], covered[identifier], leavingOutFilter(filters))
	}
	return nil
}

func (r *requiredCheck) job(file, identifier string, job workflowJob, isCovered bool, leftOutBy string) {
	name := checkName(identifier, job)
	if unknowable := unknowableName(job); unknowable != "" {
		r.report("%s: %q has %s, so its check's name can't be known. Write one job for each check.", file, name, unknowable)
		return
	}
	if other := r.reported[name]; other != "" {
		r.report("%s: %q has the same name as a job in %s, so one could pass for the other. Give each its own name.", file, name, other)
	}
	r.reported[name] = file
	if !r.required[name] {
		if !isCovered {
			r.report("%s: %q runs on pull requests but isn't required, so a pull request can merge while it fails. Add it to %s.", file, name, rulesetFile)
		}
		return
	}
	if leftOutBy != "" {
		r.report("%s: %q doesn't run on every pull request, because of its workflow's %s filter, and one without it would wait for it forever. Remove the filter.", file, name, leftOutBy)
	}
	if job.If != nil && !alwaysRuns.MatchString(string(*job.If)) {
		r.report("%s: %q can be skipped by its if, and GitHub counts a skipped check as passed. Remove the if.", file, name)
	}
}

func (r *requiredCheck) coveredJobs(jobs map[string]workflowJob) map[string]bool {
	covered := map[string]bool{}
	for identifier, job := range jobs {
		if r.required[checkName(identifier, job)] && job.If != nil && alwaysRuns.MatchString(string(*job.If)) {
			for _, needed := range job.Needs {
				covered[needed] = true
			}
		}
	}
	return covered
}

func checkName(identifier string, job workflowJob) string {
	if job.Name != "" {
		return job.Name
	}
	return identifier
}

func unknowableName(job workflowJob) string {
	switch {
	case job.Uses != "":
		return "a reusable workflow"
	case job.Strategy != nil:
		return "a strategy"
	case strings.Contains(job.Name, "${{"):
		return "an expression in its name"
	}
	return ""
}

func leavingOutFilter(filters []eventFilters) string {
	for _, filter := range filters {
		switch {
		case filter.Paths != nil:
			return "paths"
		case filter.PathsIgnore != nil:
			return "paths-ignore"
		case filter.BranchesIgnore != nil:
			return "branches-ignore"
		case filter.Branches != nil && leavesOutMain(*filter.Branches):
			return "branches"
		case filter.Types != nil && leavesOutNeededType(*filter.Types):
			return "types"
		}
	}
	return ""
}

func leavesOutMain(branches []string) bool {
	excludes := func(branch string) bool { return strings.HasPrefix(branch, "!") }
	return !slices.Contains(branches, mainBranch) || slices.ContainsFunc(branches, excludes)
}

func leavesOutNeededType(types []string) bool {
	return slices.ContainsFunc(neededTypes, func(needed string) bool { return !slices.Contains(types, needed) })
}
