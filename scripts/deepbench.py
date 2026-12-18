"""Read only from the terminal. Never put the key into the shell or a file."""

import getpass
import os
import subprocess
import sys
import warnings
from pathlib import Path

root = Path(__file__).resolve().parents[1]
binary = root / ".runtime" / ("deepbench.exe" if os.name == "nt" else "deepbench")
if not sys.stdin.isatty():
    raise SystemExit("Run from an interactive terminal for hidden input")
with warnings.catch_warnings():
    warnings.simplefilter("error", getpass.GetPassWarning)
    secret = getpass.getpass("DeepSeek API key (hidden): ").strip()
if not secret or not secret.isascii():
    raise SystemExit("Missing key")
result = subprocess.run(
    [str(binary), *sys.argv[1:]], input=(secret + "\n").encode(), cwd=root, check=False
)
raise SystemExit(result.returncode)
