import json
import pathlib

folder = pathlib.Path("/home/desk/engine")


def numbers(name):
    path = folder / name
    return [int(line) for line in path.read_text().split()] if path.exists() else []


started = numbers("started")
script = folder / "script"
print(json.dumps({"script": script.read_text() if script.exists() else "", "started": len(started), "finished": len(numbers("finished")), "samples": started}))
