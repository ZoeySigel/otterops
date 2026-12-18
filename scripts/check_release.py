"""Check publishable files and an optional offline archive without printing secrets."""

import argparse
import re
import subprocess
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TOKEN = re.compile(
    rb"sk-[a-zA-Z0-9_-]{28,}|gh[pousr]_[a-zA-Z0-9]{30,}|github_pat_[a-zA-Z0-9_]{30,}"
    rb"|-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----"
    rb"|(?:AKIA|ASIA)[A-Z0-9]{16}|eyJ[\w-]{12,}\.[\w-]{12,}\.[\w-]{12,}"
    rb"|(?:https?|amqps?|postgres(?:ql)?|mysql|redis)://[\w.-]+:[\w.+%-]+@"
)


def check(name, data):
    path = Path(name)
    if (
        ".runtime" in path.parts
        or path.name.startswith(".env")
        and path.name != ".env.example"
        or path.name in {"kubeconfig", "id_rsa", "id_ed25519", "credentials.json"}
        or path.suffix
        in {".local", ".pem", ".key", ".tmp", ".p12", ".pfx", ".kubeconfig"}
        or TOKEN.search(data)
        or TOKEN.search(data.replace(b"\0", b""))
    ):
        raise SystemExit(f"Review private content in {name}")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--zip", type=Path)
    parser.add_argument(
        "--staged", action="store_true", help="scan exact Git index blobs"
    )
    args = parser.parse_args()
    if args.staged:
        listing = subprocess.check_output(
            ["git", "ls-files", "--stage", "-z"], cwd=ROOT
        ).split(b"\0")
        entries = [entry.split(b"\t", 1) for entry in listing if entry]
        if not entries:
            raise SystemExit("Empty index")
        objects = [meta.split()[1] for meta, _ in entries]
        contents = subprocess.check_output(
            ["git", "cat-file", "--batch"], input=b"\n".join(objects) + b"\n", cwd=ROOT
        )
        pos = 0
        for _, name in entries:
            end = contents.index(b"\n", pos)
            _, kind, size = contents[pos:end].split()
            if kind != b"blob":
                raise SystemExit("Unexpected Git object")
            pos = end + 1
            check(name.decode(), contents[pos : pos + int(size)])
            pos += int(size) + 1
        print("Index blobs checked:", len(entries))
    names = (
        subprocess.check_output(
            ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
            cwd=ROOT,
        )
        .decode()
        .split("\0")
    )
    for name in filter(None, names):
        path = ROOT / name
        if path.is_file():
            check(name, path.read_bytes())
    print("Git candidates checked:", len(names) - 1)
    if args.zip:
        with zipfile.ZipFile(args.zip) as archive:
            entries = set()
            for info in archive.infolist():
                name = info.filename.replace("\\", "/")
                if name in entries:
                    raise SystemExit("Duplicate archive entry")
                check(name, archive.read(info))
                entries.add(name)
            required = {
                "OtterOps.exe",
                "web/dist/index.html",
                "docs/evaluation.md",
                "docs/paired.csv",
                "docs/OtterOps.mp4",
                "runbooks/catalog.json",
            }
            for i in range(1, 81):
                required.add(f"experiments/heldout/OO-{i:03}.json")
                for group in "CD":
                    required.add(f"experiments/deepseek/OO-{i:03}-{group}.json")
            if required - entries:
                raise SystemExit(f"Missing {len(required - entries)} required entries")
            print("ZIP integrity and contents checked:", len(entries))


if __name__ == "__main__":
    main()
