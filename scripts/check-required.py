#!/usr/bin/env python3
import json
import os
import re
import sys

RULESET = ".github/rulesets/main.json"
PULL_REQUEST_EVENTS = ("pull_request", "pull_request_target")
NEEDED_TYPES = {"opened", "synchronize", "reopened"}
GITHUB_ACTIONS = 15368
ALWAYS = re.compile(r"\s*(\$\{\{\s*always\(\)\s*\}\}|always\(\))\s*")


class Unreadable(Exception):
    pass


def as_list(value):
    return value if isinstance(value, list) else [value]


def pull_request_triggers(workflow):
    triggers = workflow.get("on")
    if isinstance(triggers, (str, list)):
        triggers = {event: None for event in as_list(triggers)}
    if not isinstance(triggers, dict):
        raise Unreadable("it names no trigger")
    return {event: triggers[event] or {} for event in PULL_REQUEST_EVENTS if event in triggers}


def leaving_out_filter(triggers):
    for filters in triggers.values():
        for name in ("paths", "paths-ignore", "branches-ignore"):
            if name in filters:
                return name
        branches = as_list(filters.get("branches", "main"))
        if "main" not in branches or any(branch.startswith("!") for branch in branches):
            return "branches"
        if "types" in filters and not NEEDED_TYPES <= set(as_list(filters["types"])):
            return "types"
    return None


def unknowable_name(job):
    if "uses" in job:
        return "a reusable workflow"
    if "strategy" in job:
        return "a strategy"
    if "${{" in job.get("name", ""):
        return "an expression in its name"
    return None


def covered_jobs(jobs, required):
    covered = set()
    for identifier, job in jobs.items():
        if job.get("name", identifier) in required and ALWAYS.fullmatch(str(job.get("if", ""))):
            covered.update(as_list(job.get("needs", [])))
    return covered


def check_workflow(file, workflow, required, reported):
    triggers = pull_request_triggers(workflow)
    if not triggers:
        return
    jobs = workflow.get("jobs")
    if not isinstance(jobs, dict) or not jobs:
        raise Unreadable("it has no jobs")
    left_out_by = leaving_out_filter(triggers)
    covered = covered_jobs(jobs, required)
    for identifier, job in jobs.items():
        name = job.get("name", identifier)
        unknowable = unknowable_name(job)
        if unknowable:
            yield f'{file}: "{name}" has {unknowable}, so its check\'s name can\'t be known. Write one job for each check.'
            continue
        if name in reported:
            yield f'{file}: "{name}" has the same name as a job in {reported[name]}, so one could pass for the other. Give each its own name.'
        reported[name] = file
        if name not in required:
            if identifier not in covered:
                yield f'{file}: "{name}" runs on pull requests but isn\'t required, so a pull request can merge while it fails. Add it to {RULESET}.'
            continue
        if left_out_by:
            yield f'{file}: "{name}" doesn\'t run on every pull request, because of its workflow\'s {left_out_by} filter, and one without it would wait for it forever. Remove the filter.'
        if "if" in job and not ALWAYS.fullmatch(str(job["if"])):
            yield f'{file}: "{name}" can be skipped by its if, and GitHub counts a skipped check as passed. Remove the if.'


def required_checks(ruleset):
    checks = [
        check
        for rule in ruleset["rules"]
        if rule["type"] == "required_status_checks"
        for check in rule["parameters"]["required_status_checks"]
    ]
    if not checks:
        raise Unreadable("it requires no check")
    for check in checks:
        if check.get("integration_id") != GITHUB_ACTIONS:
            raise Unreadable(f'"{check["context"]}" isn\'t tied to GitHub Actions, whose integration_id is {GITHUB_ACTIONS}')
    return {check["context"] for check in checks}


def read(path):
    with open(path, encoding="utf-8") as file:
        return json.load(file)


def main():
    if len(sys.argv) != 3:
        print("usage: scripts/check-required.py FOLDER_OF_WORKFLOWS_AS_JSON RULESET", file=sys.stderr)
        sys.exit(2)
    folder, ruleset = sys.argv[1:]
    problems = []
    reported = {}
    reading = ruleset
    try:
        required = required_checks(read(ruleset))
        workflows = sorted(os.listdir(folder))
        if not workflows:
            raise Unreadable(f"{folder} holds no workflow")
        for entry in workflows:
            reading = ".github/workflows/" + entry.removesuffix(".json")
            problems += check_workflow(reading, read(os.path.join(folder, entry)), required, reported)
    except (OSError, ValueError, KeyError, TypeError, AttributeError, Unreadable) as error:
        print(f"check-required: can't read {reading}: {error}", file=sys.stderr)
        sys.exit(2)
    for name in sorted(required - reported.keys()):
        problems.append(f'{RULESET}: "{name}" is required, but no job that runs on pull requests has that name, so every pull request would wait for it forever.')
    if problems:
        print("\n".join(problems))
        print(f"Required checks: {len(problems)} problem(s).")
        sys.exit(1)
    print(f"Required checks: the {len(required)} checks that pull requests report and the ones {RULESET} requires agree.")


if __name__ == "__main__":
    main()
