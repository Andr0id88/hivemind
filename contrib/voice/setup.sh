#!/usr/bin/env bash
# Build a pinned local engine and verify its multilingual model. No audio leaves
# the computer; network access is used only for these installation downloads.
set -euo pipefail
voice_dir="${XDG_DATA_HOME:-$HOME/.local/share}/hivemind/voice"
voice_commit=d1be6fde11ac6e0407606b4e42fe72d34add8037
voice_model_sha=ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb
for tool in git cmake c++ curl sha256sum ffmpeg pactl; do
  command -v "$tool" >/dev/null || { echo "Install $tool, then run this script again." >&2; exit 1; }
done
voice_build=$(mktemp -d -t hivemind-voice-setup.XXXXXXXX)
trap 'rm -rf -- "$voice_build"' EXIT
git clone --depth 1 --branch v1.9.5 https://github.com/ggml-org/whisper.cpp.git "$voice_build/source"
test "$(git -C "$voice_build/source" rev-parse HEAD)" = "$voice_commit"
cmake -S "$voice_build/source" -B "$voice_build/build" -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF
cmake --build "$voice_build/build" --target whisper-cli -j 4
curl --fail --location --retry 3 https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small-q5_1.bin -o "$voice_build/ggml-small-q5_1.bin"
printf '%s  %s\n' "$voice_model_sha" "$voice_build/ggml-small-q5_1.bin" | sha256sum --check
install -d -m 0700 "$voice_dir"
install -m 0755 "$voice_build/build/bin/whisper-cli" "$voice_dir/.whisper-cli.new"
install -m 0600 "$voice_build/ggml-small-q5_1.bin" "$voice_dir/.model.new"
install -m 0644 "$voice_build/source/LICENSE" "$voice_dir/whisper-LICENSE"
mv -f "$voice_dir/.model.new" "$voice_dir/ggml-small-q5_1.bin"
mv -f "$voice_dir/.whisper-cli.new" "$voice_dir/whisper-cli"
echo "Local voice engine installed in $voice_dir. Refresh Settings → Voice."
