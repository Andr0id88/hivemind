#!/usr/bin/env bash
# Only for disposable GitHub runners. Playwright also runs apt-get update.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && -d ${RUNNER_TEMP:-} ]] || exit 1

# The runner's optional Microsoft feed can return 403 even when Ubuntu is healthy.
# Set aside its dedicated source files for this job. Keep apt signature checks on.
for source in /etc/apt/sources.list.d/*.{list,sources}; do
  [[ -f "$source" ]] || continue
  if [[ $(grep -Eo 'https?://[^/[:space:]]+' "$source" | sort -u) == https://packages.microsoft.com ]]; then
    sudo mv -- "$source" "$RUNNER_TEMP/"
  fi
done

# Avoid the Azure mirror's intermittent slow downloads.
for source in /etc/apt/sources.list /etc/apt/sources.list.d/*.{sources,list} /etc/apt/apt-mirrors*.txt; do
  [[ -f "$source" ]] || continue
  sudo sed -i 's|http://azure.archive.ubuntu.com/ubuntu|https://archive.ubuntu.com/ubuntu|g' "$source"
done
