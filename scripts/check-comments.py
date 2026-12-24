#!/usr/bin/env python3
import ast
import io
import json
import os
import re
import subprocess
import sys
import tokenize

COMMENT = "comment"
SUPPRESSION = "suppressed warning"
GO_DIRECTIVE = re.compile(r"//go:(build|embed) \S.*")
C_BUILD_CONSTRAINT = re.compile(r"//go:build \S.*")
CGO_LINE = re.compile(r'#include [<"][^<>"]+[>"]|#cgo [^:]*:.+')
CGO_WARNING_OFF = re.compile(r"\s(-w|-Wno-\S+)(\s|$)")
C_WARNING_OFF = re.compile(
    r"^[ \t]*#[ \t]*pragma\b(?:[^\\\n]|\\\n|\\.)*\b(diagnostic|system_header|warning)\b|\b_Pragma\b", re.MULTILINE
)
BLOCK_SCALAR = re.compile(r"[|>](?:[-+]?([1-9])?|([1-9])[-+])(?=\s|$)")
EXPRESSION = re.compile(r"\$\{\{.*?\}\}", re.DOTALL)
HEREDOC = re.compile(r"(?<!<)<<(-?)[ \t]*((?:'[^'\n]*'|\"[^\"\n]*\"|\\.|[^\s'\"\\;&|<>()])+)")
DOCKER_SHELL = re.compile(r"\s*(ONBUILD\s+)?(RUN|CMD|ENTRYPOINT|HEALTHCHECK)\b", re.IGNORECASE)
DOCKER_HEREDOC_SCRIPT = re.compile(r"\s*(ONBUILD\s+)?RUN\s+(--\S+\s+)*<<", re.IGNORECASE)
DOCKER_HEREDOC = re.compile(r"\s*(ONBUILD\s+)?(RUN|COPY|ADD)\b", re.IGNORECASE)
SHELL_COMMAND_STARTERS = {"then", "do", "else", "elif", "if", "while", "until", "!", "{", "time"}
YAML_ESCAPES = {"n": "\n", "t": "\t"}


class Unreadable(Exception):
    def __init__(self, line, reason):
        super().__init__(reason)
        self.line = line
        self.reason = reason


def line_at(text, position):
    return text.count("\n", 0, position) + 1


def end_of_line(text, position):
    end = text.find("\n", position)
    return len(text) if end < 0 else end


def end_of_quoted(text, start, quote, escapes):
    position = start + 1
    while position < len(text):
        if escapes and text[position] == "\\":
            position += 2
        elif text[position] == quote:
            return position + 1
        else:
            position += 1
    raise Unreadable(line_at(text, start), f"{quote} is never closed")


def c_style_comments(text, raw_quote):
    backslash_joins_lines = raw_quote is None
    position = 0
    while position < len(text):
        character = text[position]
        if text.startswith("//", position):
            end = end_of_line(text, position)
            while backslash_joins_lines and text[end - 1] == "\\" and end < len(text):
                end = end_of_line(text, end + 1)
            yield position, end
            position = end
        elif text.startswith("/*", position):
            end = text.find("*/", position + 2)
            if end < 0:
                raise Unreadable(line_at(text, position), "/* is never closed")
            yield position, end + 2
            position = end + 2
        elif character == raw_quote:
            position = end_of_quoted(text, position, character, escapes=False)
        elif character in "\"'":
            end = end_of_quoted(text, position, character, escapes=True)
            if re.search(r"(?<!\\)\n", text[position:end]):
                raise Unreadable(line_at(text, position), f"{character} isn't closed on its line")
            position = end
        else:
            position += 1


def starts_line(text, position):
    return position == 0 or text[position - 1] == "\n"


def cgo_preamble(text, comments):
    start_of_import = re.search(r'^import "C"$', text, re.MULTILINE)
    if start_of_import is None:
        return []
    preamble = []
    below = start_of_import.start()
    for start, end in reversed(comments):
        if end + 1 != below or not starts_line(text, start):
            continue
        preamble.append((start, end))
        below = start
        if text.startswith("/*", start):
            break
    return preamble


def check_cgo_preamble(text, start, end):
    first = line_at(text, start)
    lines = text[start:end].split("\n")
    if lines[0].startswith("/*"):
        lines[0] = lines[0][2:]
        lines[-1] = lines[-1][:-2]
        edges = {0, len(lines) - 1}
    else:
        lines[0] = lines[0][2:]
        edges = set()
    for offset, line in enumerate(lines):
        content = line.strip()
        if not content and offset in edges:
            continue
        if not CGO_LINE.fullmatch(content) or re.search(r"(^|\s)(//|/\*)", content):
            yield first + offset, COMMENT
        elif content.startswith("#cgo") and CGO_WARNING_OFF.search(content):
            yield first + offset, SUPPRESSION


def check_go(text):
    comments = list(c_style_comments(text, "`"))
    preamble = cgo_preamble(text, comments)
    for start, end in comments:
        if (start, end) in preamble:
            yield from check_cgo_preamble(text, start, end)
        elif not (starts_line(text, start) and GO_DIRECTIVE.fullmatch(text[start:end])):
            yield line_at(text, start), COMMENT


def check_go_mod(text):
    for start, end in c_style_comments(text, "`"):
        requirement = text[text.rfind("\n", 0, start) + 1:start].strip()
        if text[start:end] != "// indirect" or not requirement:
            yield line_at(text, start), COMMENT


def check_c(text):
    for start, end in c_style_comments(text, None):
        if not (starts_line(text, start) and C_BUILD_CONSTRAINT.fullmatch(text[start:end])):
            yield line_at(text, start), COMMENT
    for match in C_WARNING_OFF.finditer(text):
        yield line_at(text, match.start()), SUPPRESSION


def check_python(text):
    try:
        for token in tokenize.generate_tokens(io.StringIO(text).readline):
            is_shebang = token.start == (1, 0) and token.string.startswith("#!")
            if token.type == tokenize.COMMENT and not is_shebang:
                yield token.start[0], COMMENT
        tree = ast.parse(text)
    except (tokenize.TokenError, SyntaxError) as error:
        raise Unreadable(getattr(error, "lineno", None) or 1, str(error)) from error
    for node in ast.walk(tree):
        if isinstance(node, ast.Expr) and isinstance(node.value, ast.Constant) and isinstance(node.value.value, str):
            yield node.lineno, "docstring or unused string"


class Shell:
    def __init__(self, text):
        self.text = text
        self.comments = []
        self.heredocs = []

    def scan(self):
        self.commands(0, None)
        return self.comments

    def unclosed(self, start, what):
        return Unreadable(line_at(self.text, start), f"{what} is never closed")

    def commands(self, start, closer):
        text = self.text
        position = start
        word = ""
        word_open = False
        expects_command = True
        open_constructs = []
        while position < len(text):
            character = text[position]
            if text.startswith("\\\n", position):
                position += 2
                continue
            if character == "#" and not word_open:
                self.comments.append(position)
                position = end_of_line(text, position)
                continue
            if character == closer and closer == "`":
                return position + 1
            if character in " \t\n;&|()<>":
                if word_open:
                    if expects_command and word == "case":
                        open_constructs.append("case")
                    elif expects_command and word == "esac" and open_constructs[-1:] == ["case"]:
                        open_constructs.pop()
                    expects_command = expects_command and word in SHELL_COMMAND_STARTERS
                word = ""
                word_open = False
                if character in "\n;&|()":
                    expects_command = True
                if character == "\n":
                    position = self.heredoc_bodies(position + 1)
                elif text.startswith("((", position):
                    position = self.arithmetic(position) or position + 1
                    if text[position - 1] == "(":
                        open_constructs.append("(")
                elif character == "(":
                    open_constructs.append("(")
                    position += 1
                elif character == ")":
                    if open_constructs[-1:] == ["("]:
                        open_constructs.pop()
                    elif closer == ")" and not open_constructs:
                        return position + 1
                    position += 1
                elif text.startswith("<<<", position):
                    position += 3
                elif text.startswith("<<", position):
                    position = self.heredoc_start(position)
                else:
                    position += 1
                continue
            word_open = True
            end = self.word_part(position)
            word += text[position:end]
            position = end
        if closer:
            raise self.unclosed(start - 1, "a command substitution")
        if self.heredocs:
            raise self.unclosed(len(text), "a here-document")
        return position

    def word_part(self, position):
        text = self.text
        character = text[position]
        if character == "\\":
            return position + 2
        if character == "'":
            return end_of_quoted(text, position, "'", escapes=False)
        if text.startswith("$'", position):
            return end_of_quoted(text, position + 1, "'", escapes=True)
        if character == '"':
            return self.double_quoted(position)
        return self.expansion(position, quoted=False) or position + 1

    def expansion(self, position, quoted):
        text = self.text
        if text.startswith("$((", position):
            end = self.arithmetic(position + 1)
            if end:
                return end
        if text.startswith("$(", position):
            return self.commands(position + 2, ")")
        if text.startswith("${", position):
            return self.parameter(position, quoted)
        if text[position] == "`":
            return self.commands(position + 1, "`")
        return None

    def double_quoted(self, start):
        position = start + 1
        while position < len(self.text):
            if self.text[position] == '"':
                return position + 1
            if self.text[position] == "\\":
                position += 2
            else:
                position = self.expansion(position, quoted=True) or position + 1
        raise self.unclosed(start, '"')

    def parameter(self, start, quoted):
        position = start + 2
        while position < len(self.text):
            if self.text[position] == "}":
                return position + 1
            literal_quote = quoted and self.text[position] == "'"
            position = position + 1 if literal_quote else self.word_part(position)
        raise self.unclosed(start, "${")

    def arithmetic(self, start):
        position = start + 2
        depth = 0
        while position < len(self.text):
            character = self.text[position]
            if character == "(":
                depth += 1
            elif character == ")" and depth:
                depth -= 1
            elif character == ")":
                return position + 2 if self.text.startswith("))", position) else None
            position = self.expansion(position, quoted=True) or position + 1
        return None

    def heredoc_start(self, position):
        match = HEREDOC.match(self.text, position)
        if match is None:
            raise Unreadable(line_at(self.text, position), "<< has no delimiter")
        delimiter = re.sub(r"['\"\\]", "", match[2])
        self.heredocs.append((delimiter, bool(match[1]), delimiter == match[2]))
        return match.end()

    def heredoc_bodies(self, position):
        pending, self.heredocs = self.heredocs, []
        for delimiter, strips_tabs, expands in pending:
            start = position
            while True:
                if position >= len(self.text):
                    raise self.unclosed(start - 1, f"the here-document {delimiter}")
                end = end_of_line(self.text, position)
                line = self.text[position:end]
                if (line.lstrip("\t") if strips_tabs else line) == delimiter:
                    break
                position = end + 1
            if expands:
                self.expanded_body(start, position)
            position = min(end + 1, len(self.text))
        return position

    def expanded_body(self, position, end):
        while position < end:
            if self.text[position] == "\\":
                position += 2
            else:
                position = self.expansion(position, quoted=True) or position + 1


def shell_comments(text, first_line):
    try:
        return [first_line + line_at(text, position) - 1 for position in Shell(text).scan()]
    except Unreadable as error:
        raise Unreadable(first_line + error.line - 1, error.reason) from error


def check_shell(text):
    for line in shell_comments(text, 1):
        if line > 1 or not text.startswith("#!"):
            yield line, COMMENT


class Yaml:
    def __init__(self, text):
        self.text = text
        self.comments = []
        self.run_scripts = []

    def scan(self):
        text = self.text
        position = 0
        parent = -1
        depth = 0
        key = ""
        node_start = 0
        expects_node = True
        in_plain = False
        after_quoted = False
        while position < len(text):
            character = text[position]
            if starts_line(text, position):
                indent = len(text[position:end_of_line(text, position)]) - len(
                    text[position:end_of_line(text, position)].lstrip(" ")
                )
                content = position + indent
                if content < len(text) and text[content] not in "\n#" and depth == 0:
                    if text.startswith(("---", "..."), position) and text[position + 3:position + 4] in ("", " ", "\n"):
                        parent, expects_node, in_plain, position = -1, True, False, position + 3
                        continue
                    if not (in_plain and indent > parent):
                        expects_node, in_plain = True, False
                        if indent <= parent:
                            parent = indent - 1
                            key = ""
                if indent:
                    position = content
                    continue
            if character == "#" and (starts_line(text, position) or text[position - 1] in " \t"):
                self.comments.append(line_at(text, position))
                in_plain = False
                position = end_of_line(text, position)
                continue
            follows = text[position + 1:position + 2]
            ends_key = follows in ("", " ", "\t", "\n") or (depth and (follows in ",[]{}" or after_quoted))
            if character in " \t\n":
                position += 1
            elif depth and character in "]}":
                depth -= 1
                expects_node, in_plain, after_quoted = False, False, True
                position += 1
            elif depth and character == ",":
                expects_node, in_plain, after_quoted, key = True, False, False, ""
                position += 1
            elif character == ":" and ends_key:
                if not expects_node:
                    key = text[node_start:position].strip().strip("'\"")
                    if depth == 0:
                        parent = node_start - text.rfind("\n", 0, node_start) - 1
                expects_node, in_plain, after_quoted = True, False, False
                position += 1
            elif not expects_node:
                position += 1
            elif character in "\"'":
                node_start = position
                position = self.quoted(position, key)
                expects_node, in_plain, after_quoted = False, False, True
            elif character in "[{":
                depth += 1
                key = ""
                position += 1
            elif character in "-?" and follows in ("", " ", "\t", "\n"):
                parent = position - text.rfind("\n", 0, position) - 1
                key = ""
                position += 1
            elif character in "&!":
                position = re.compile(r"\S+").match(text, position).end()
            elif character in "|>" and depth == 0:
                position = self.block_scalar(position, parent, key)
                expects_node, in_plain, after_quoted, key = True, False, False, ""
            else:
                node_start = position
                expects_node, in_plain, after_quoted = False, True, False
                position += 1
        if depth:
            raise Unreadable(line_at(text, len(text)), "[ or { is never closed")

    def quoted(self, start, key):
        text = self.text
        quote = text[start]
        end = end_of_quoted(text, start, quote, escapes=quote == '"')
        while quote == "'" and text.startswith("'", end):
            end = end_of_quoted(text, end, quote, escapes=False)
        if key == "run":
            value = text[start + 1:end - 1]
            if quote == "'":
                value = value.replace("''", "'")
            else:
                value = re.sub(r"\\(.)", lambda match: YAML_ESCAPES.get(match[1], match[1]), value)
            self.run_scripts.append((line_at(text, start), value))
        return end

    def block_scalar(self, start, parent, key):
        text = self.text
        header = BLOCK_SCALAR.match(text, start)
        if header is None:
            raise Unreadable(line_at(text, start), "the block scalar's header is malformed")
        header_end = end_of_line(text, start)
        rest = text[header.end():header_end]
        if rest.lstrip().startswith("#"):
            self.comments.append(line_at(text, start))
        digit = header[1] or header[2]
        indent = max(parent, 0) + int(digit) if digit else None
        position = header_end + 1
        body = []
        while position < len(text):
            end = end_of_line(text, position)
            line = text[position:end]
            if line.strip(" "):
                spaces = len(line) - len(line.lstrip(" "))
                if indent is None:
                    indent = max(spaces, parent + 1)
                if spaces < indent:
                    break
            body.append(line[indent or len(line):])
            position = end + 1
        if key == "run":
            self.run_scripts.append((line_at(text, start) + 1, "\n".join(body)))
        return min(position, len(text))


def check_yaml(text):
    document = Yaml(text)
    document.scan()
    for line in document.comments:
        yield line, COMMENT
    for first_line, script in document.run_scripts:
        shell = EXPRESSION.sub(lambda match: re.sub(r"[^\n]", "x", match[0]), script)
        for line in shell_comments(shell, first_line):
            yield line, COMMENT


def check_dockerfile(text):
    lines = text.split("\n")
    instruction = []
    index = 0
    while index < len(lines):
        line = lines[index].rstrip()
        index += 1
        is_comment = line.lstrip().startswith("#")
        if is_comment:
            yield index, COMMENT
        if is_comment or not line:
            if instruction:
                instruction.append("\\")
            if index < len(lines):
                continue
        else:
            instruction.append(line)
        if line.endswith("\\") and index < len(lines):
            continue
        first_line = index - len(instruction) + 1
        script = "\n".join(instruction)
        instruction = []
        body_start = index
        if DOCKER_HEREDOC.match(script):
            index = end_of_docker_heredocs(script, lines, index)
        body = "\n".join(lines[body_start:index])
        if DOCKER_SHELL.match(script):
            for number in shell_comments(f"{script}\n{body}", first_line):
                yield number, COMMENT
        if DOCKER_HEREDOC_SCRIPT.match(script):
            for number in shell_comments(body, body_start + 1):
                yield number, COMMENT


def end_of_docker_heredocs(script, lines, index):
    start = index
    for strips_tabs, word in HEREDOC.findall(script):
        delimiter = re.sub(r"['\"\\]", "", word)
        while index < len(lines) and (lines[index].lstrip("\t") if strips_tabs else lines[index]) != delimiter:
            index += 1
        if index == len(lines):
            raise Unreadable(start, f"the here-document {delimiter} is never closed")
        index += 1
    return index


def check_json(text):
    try:
        json.loads(text)
    except json.JSONDecodeError as error:
        raise Unreadable(error.lineno, f"not plain JSON: {error.msg}") from error
    return []


def check_toml(text):
    position = 0
    while position < len(text):
        character = text[position]
        if character == "#":
            yield line_at(text, position), COMMENT
            position = end_of_line(text, position)
        elif text.startswith(('"""', "'''"), position):
            position = end_of_toml_block(text, position)
        elif character in "\"'":
            end = end_of_quoted(text, position, character, escapes=character == '"')
            if "\n" in text[position:end]:
                raise Unreadable(line_at(text, position), f"{character} isn't closed on its line")
            position = end
        else:
            position += 1


def end_of_toml_block(text, start):
    quote = text[start]
    position = start + 3
    while position < len(text):
        if quote == '"' and text[position] == "\\":
            position += 2
        elif text.startswith(quote * 3, position):
            position += 3
            while text.startswith(quote, position):
                position += 1
            return position
        else:
            position += 1
    raise Unreadable(line_at(text, start), f"{quote * 3} is never closed")


def check_gitignore(text):
    for number, line in enumerate(text.split("\n"), 1):
        if line.startswith("#"):
            yield number, COMMENT


def check_codeowners(text):
    for number, line in enumerate(text.split("\n"), 1):
        if re.search(r"(^|\s)#", line):
            yield number, COMMENT


def has_no_comment_syntax(_):
    return []


BY_NAME = {
    ".gitignore": check_gitignore,
    "CODEOWNERS": check_codeowners,
    "Dockerfile": check_dockerfile,
    "LICENSE": has_no_comment_syntax,
    "go.mod": check_go_mod,
    "go.sum": has_no_comment_syntax,
}
BY_SUFFIX = {
    ".c": check_c,
    ".go": check_go,
    ".h": check_c,
    ".json": check_json,
    ".m": check_c,
    ".md": has_no_comment_syntax,
    ".py": check_python,
    ".sh": check_shell,
    ".toml": check_toml,
    ".wav": has_no_comment_syntax,
    ".yaml": check_yaml,
    ".yml": check_yaml,
}
BY_INTERPRETER = {"bash": check_shell, "python3": check_python, "sh": check_shell}


def checker_for(path, content):
    name = os.path.basename(path)
    suffix = os.path.splitext(name)[1]
    if name in BY_NAME:
        return BY_NAME[name]
    if suffix:
        return BY_SUFFIX.get(suffix)
    first_line = content.split(b"\n", 1)[0].decode("utf-8", "replace")
    if not first_line.startswith("#!"):
        return None
    program, *arguments = first_line[2:].split() or [""]
    if os.path.basename(program) == "env" and len(arguments) == 1:
        program = arguments[0]
    return BY_INTERPRETER.get(os.path.basename(program))


def git_files(*options):
    listed = subprocess.run(["git", "ls-files", "-z", *options], check=True, stdout=subprocess.PIPE).stdout
    return {os.fsdecode(path) for path in listed.split(b"\0") if path}


def violations_in(path):
    if os.path.islink(path) or os.path.isdir(path):
        return [(1, "unknown file type: a symbolic link or submodule")]
    with open(path, "rb") as file:
        content = file.read()
    checker = checker_for(path, content)
    if checker is None:
        return [(1, "unknown file type: teach scripts/check-comments.py to read it")]
    if checker is has_no_comment_syntax:
        return []
    try:
        return sorted(set(checker(content.decode("utf-8").replace("\r\n", "\n"))))
    except UnicodeDecodeError as error:
        return [(content.count(b"\n", 0, error.start) + 1, "not UTF-8 text")]
    except Unreadable as error:
        return [(error.line, f"can't be read: {error.reason}")]


def main():
    os.chdir(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    files = sorted(git_files("--cached", "--others", "--exclude-standard") - git_files("--deleted"))
    if not files:
        sys.exit("check-comments: found no files to check")
    count = 0
    for path in files:
        for line, problem in violations_in(path):
            print(f"{path}:{line}: {problem}")
            count += 1
    if count:
        sys.exit(f"check-comments: {count} violation(s) in {len(files)} files; CLAUDE.md says what is allowed")
    print(f"check-comments: {len(files)} files hold no comment and no suppressed warning")


if __name__ == "__main__":
    main()
