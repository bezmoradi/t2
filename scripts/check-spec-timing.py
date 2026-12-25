#!/usr/bin/env python3
import json
import pathlib
import sys

READY_SIGNS = ("Daemon Started", "X11 isn't used")
KEY_COMMANDS = {"hold-keys", "release-keys", "hold-right-ctrl-shift", "release-right-ctrl-shift"}
READS_OF_T2 = {"desk.output", "desktop.text", "desktop.clipboard", "files.read"}
COMMANDS_READING_T2 = {"engine-received", "microphone-processes", "recording-state", "saved-loudness"}
NOTHING = (0, False, "")
STILL_RUNNING = "$.exited"
WINDOWS = ("eventually", "consistently", "never")


class Unreadable(Exception):
    pass


def command_of(step):
    return (step.get("with") or {}).get("command", "")


def starts_t2(step):
    return step["do"] == "desk.start" and command_of(step).split("-")[0] == "t2"


def sends_keys(step):
    return step["do"] == "desktop.keys" or command_of(step) in KEY_COMMANDS


def reads_t2(step):
    return step["do"] in READS_OF_T2 or command_of(step) in COMMANDS_READING_T2


def has_window(step):
    return any(window in step for window in WINDOWS)


def holds_ready_sign(step):
    expected = json.dumps(step.get("expect") or {}, ensure_ascii=False)
    return "eventually" in step and step["do"] == "desk.output" and any(sign in expected for sign in READY_SIGNS)


def expects_nothing(step):
    if "never" in step:
        return True
    expected = step.get("expect") or {}
    absent = any(value in NOTHING and path != STILL_RUNNING for path, value in (expected.get("equal") or {}).items())
    return "consistently" in step and (absent or bool(expected.get("excludes")))


def problems_in(scenario):
    not_ready = set()
    unanswered_act = None
    for step in scenario["steps"]:
        name = step["id"]
        signals_t2 = step["do"] == "desk.signal" and step.get("on") in not_ready
        if starts_t2(step):
            not_ready.add(step["as"])
        elif signals_t2 or (sends_keys(step) and not_ready):
            yield name, "acts before t2 said it is ready: wait for one of " + " or ".join(map(repr, READY_SIGNS)) + " first"
        if holds_ready_sign(step):
            not_ready.discard(step["on"])
        if "eventually" in step:
            unanswered_act = None
        elif unanswered_act and expects_nothing(step):
            yield name, f"looks for nothing right after {unanswered_act}: wait first for a sign that the moment has passed"
        elif unanswered_act and reads_t2(step) and not has_window(step):
            yield name, f"looks once right after {unanswered_act}: use eventually"
        if sends_keys(step) or step["do"] == "desk.signal":
            unanswered_act = name


def scenarios_in(path):
    specification = json.loads(path.read_text(encoding="utf-8"))
    if set(specification) != {"scenarios"}:
        raise Unreadable(f"{path.stem} holds {', '.join(specification)}: teach this check to read it")
    return specification["scenarios"]


def main():
    if len(sys.argv) != 2:
        print("usage: scripts/check-spec-timing.py FOLDER (of the specifications as JSON)", file=sys.stderr)
        return 2
    paths = sorted(pathlib.Path(sys.argv[1]).glob("*.json"))
    if not paths:
        print(f"check-spec-timing: no specification in {sys.argv[1]}", file=sys.stderr)
        return 2
    checked = 0
    found = 0
    for path in paths:
        try:
            scenarios = scenarios_in(path)
        except Unreadable as reason:
            print(f"check-spec-timing: {reason}", file=sys.stderr)
            return 2
        for scenario in scenarios:
            checked += 1
            for step, problem in problems_in(scenario):
                found += 1
                print(f"proctor/specs/{path.stem}: {scenario['id']} step {step} {problem}")
    if found:
        print(f"check-spec-timing: {found} steps depend on how fast the machine is")
        return 1
    print(f"check-spec-timing: {checked} scenarios wait for t2 before they act or judge")
    return 0


if __name__ == "__main__":
    sys.exit(main())
