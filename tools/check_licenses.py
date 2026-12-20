"""Compare the notices shipped with PDF Stamp to the Go sources used to build it."""
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
TARGETS = ("windows/amd64", "darwin/arm64", "darwin/amd64", "linux/amd64")
NOTICE = re.compile(r"^(?:licen[cs]e|copying|notice|copyright|ofl)(?:$|[._-])", re.I)


def normalize(text):
    return " ".join(text.split())


def read_notices(text):
    # Consecutive paths above a divider share a single license text.
    sections = re.split(r"(?m)^-{60}$", text)
    paths = sections[0].strip().split("\n\n")[-1]
    result = {}
    for i, section in enumerate(sections[1:], 1):
        body, following = section, ""
        if i < len(sections) - 1:
            body, following = section.rstrip().rsplit("\n\n", 1)
        for name in paths.strip().splitlines():
            result[name.strip()] = normalize(body)
        paths = following
    return result


def dependencies():
    # Resolve the actual program, excluding tests, developer tools and unused
    # go.mod entries. go list needs the target's cgo setting but no cross-compiler.
    fmt = "{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Module.Dir}}|{{.Dir}}{{end}}{{end}}"
    modules = {}
    for target in TARGETS:
        system, arch = target.split("/")
        env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="1", GOWORK="off")
        cmd = ["go", "list", "-mod=readonly", "-deps", "-f", fmt]
        if system == "linux":
            cmd.append("-tags=novulkan")
        output = subprocess.check_output(cmd + ["."], cwd=ROOT, env=env, text=True)
        names = set()
        for line in output.splitlines():
            if not line:
                continue
            name, base, pkg = line.split("|")
            names.add(name)
            root = Path(base)
            folder = Path(pkg)
            folder.relative_to(root)  # Guard the ancestor walk.
            dirs = modules.setdefault(name, set())
            while folder not in dirs:
                dirs.add(folder)
                if folder == root:
                    break
                folder = folder.parent
        if not names:
            raise ValueError(f"{target}: go list returned no dependencies")
        print(f"{target}: {len(names)} modules")
    return modules


def check(notices, modules):
    errors = []
    count = 0
    for name, folders in sorted(modules.items()):
        root = min(folders, key=lambda d: len(d.parts))
        found = False
        for folder in sorted(folders):
            for path in sorted(folder.iterdir()):
                if not NOTICE.match(path.name) or not path.is_file():
                    continue
                if not path.name.lower().startswith(("notice", "copyright")):
                    found = True
                count += 1
                key = name + "/" + path.relative_to(root).as_posix()
                if key not in notices:
                    errors.append(f"Missing entry: {key}")
                    continue
                original = normalize(path.read_text(encoding="utf-8-sig"))
                if not original or notices[key] != original:
                    errors.append(f"License or notice text differs: {key}")
        if not found:
            errors.append(f"No license files found for {name}. Review this module manually.")
    print(f"Checked {count} notices across {len(modules)} sources.")
    return errors


def main():
    notices = read_notices((ROOT / "THIRD_PARTY.txt").read_text(encoding="utf-8-sig"))
    modules = dependencies()
    goroot = subprocess.check_output(["go", "env", "GOROOT"], cwd=ROOT, text=True).strip()
    modules["Go"] = {Path(goroot)}
    errors = check(notices, modules)
    # These font notices are supplied separately from Go module license files.
    for name in ("Arimo-OFL.txt", "Cousine-OFL.txt", "Tinos-OFL.txt", "GoFonts-LICENSE.txt"):
        if not notices.get(name):
            errors.append(f"Missing font notice: {name}")
    if errors:
        print("\n".join(errors), file=sys.stderr)
        sys.exit("Review the upstream terms and update THIRD_PARTY.txt before releasing.")


if __name__ == "__main__":
    main()
