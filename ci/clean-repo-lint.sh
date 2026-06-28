#!/usr/bin/env bash
# Fails if internal-process vocabulary or issue IDs leak into shippable files.
# Scans tracked files only (the local issue tracker is gitignored).
set -euo pipefail

# Word-bounded so common words don't false-positive.
PATTERN='\bphase[ -]?[0-9]|\bspike\b|\bepic\b|\bdg-[0-9a-z]{4,}\b'

if git grep -nIP -i "$PATTERN" -- . ':(exclude)ci/clean-repo-lint.sh'; then
  echo
  echo "✗ clean-repo lint: internal-process references found above — must not ship."
  exit 1
fi
echo "✓ clean-repo lint: no internal-process references."
