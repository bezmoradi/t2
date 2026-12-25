#!/usr/bin/env python3
import struct
import sys

MAGIC_64_LITTLE_ENDIAN = 0xFEEDFACF
HEADER = struct.Struct("<8I")
LOAD_COMMAND = struct.Struct("<2I")
MACHINES = {0x01000007: "x86_64", 0x0100000C: "arm64"}
LOAD_DYLIB = 0xC
BUILD_VERSION = 0x32
MACOS = 1


def version_text(packed):
    return f"{packed >> 16}.{packed >> 8 & 0xFF}"


def facts(program):
    magic, machine, _, _, commands, _, _, _ = HEADER.unpack_from(program)
    if magic != MAGIC_64_LITTLE_ENDIAN:
        raise ValueError("it isn't a program for one 64-bit Mac processor")
    yield f"machine {MACHINES.get(machine, hex(machine))}"
    position = HEADER.size
    for _ in range(commands):
        kind, size = LOAD_COMMAND.unpack_from(program, position)
        if size < LOAD_COMMAND.size or position + size > len(program):
            raise ValueError("a load command is damaged")
        command = program[position : position + size]
        if kind == LOAD_DYLIB:
            (name_at,) = struct.unpack_from("<I", command, LOAD_COMMAND.size)
            yield f"library {command[name_at:].split(bytes(1))[0].decode()}"
        elif kind == BUILD_VERSION:
            platform, minimum = struct.unpack_from("<2I", command, LOAD_COMMAND.size)
            yield f"{'macos' if platform == MACOS else 'platform-' + str(platform)} {version_text(minimum)}"
        position += size


def main():
    if len(sys.argv) != 2:
        print("usage: scripts/macho-facts.py PROGRAM", file=sys.stderr)
        return 2
    try:
        with open(sys.argv[1], "rb") as file:
            print("\n".join(facts(file.read())))
    except (OSError, ValueError, struct.error) as reason:
        print(f"macho-facts: {sys.argv[1]}: {reason}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
