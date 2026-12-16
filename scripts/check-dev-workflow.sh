#!/usr/bin/env bash
set -eu

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

if command -v go >/dev/null 2>&1; then
    printf 'go: '
    go version
else
    printf '%s\n' 'go: unavailable'
fi

for executable in node npm python3 uv docker make; do
    if command -v "$executable" >/dev/null 2>&1; then
        printf '%s: ' "$executable"
        "$executable" --version 2>/dev/null | sed -n '1p'
    else
        printf '%s: unavailable\n' "$executable"
    fi
done

if command -v node >/dev/null 2>&1 && [ "$(node -p 'Number(process.versions.node.split(".")[0])')" -lt 22 ]; then
    printf '%s\n' 'Frontend requires Node.js 22. Select it in the current shell.'
fi

for file in .env .env.local frontend/node_modules docreader/.venv; do
    if [ -e "$file" ]; then
        printf '%s: present\n' "$file"
    else
        printf '%s: absent\n' "$file"
    fi
done

if [ -x docreader/.venv/bin/python ]; then
    printf 'DocReader Python: '
    docreader/.venv/bin/python --version
fi
