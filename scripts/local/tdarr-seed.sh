#!/bin/sh
# Add a small sample library to the local Tdarr. Runs inside its container: see `task dev:up`.
set -eu

export TDARR_API_KEY="${seededApiKey:?}"

# Tdarr reports healthy a few seconds before its node connects.
tries=0
until nodes=$(tdarr-cli node list 2>&1) && echo "$nodes" | grep -q "\"nodeName\": \"${nodeName:?}\""; do
  tries=$((tries + 1))
  if [ "$tries" -ge 120 ]; then
    echo "ERROR: Tdarr's node didn't connect within a minute. Last answer: $nodes" >&2
    exit 1
  fi
  sleep 0.5
done

# Show a command's output only if it fails.
quiet() {
  out=$("$@" 2>&1) || {
    echo "$out" >&2
    exit 1
  }
}

# Usage: clip <ffmpeg output options>. Makes a 2-second test pattern with a tone.
clip() {
  ffmpeg -nostdin -v error -y -f lavfi -i testsrc2=size=320x180:rate=10:duration=2 \
    -f lavfi -i sine=duration=2 "$@"
}

if ! tdarr-cli library get Sample >/dev/null 2>&1; then
  mkdir -p /media/sample
  cd /media/sample
  clip -c:v libx264 -c:a aac h264-aac.mp4
  clip -c:v libx264 -c:a ac3 h264-ac3.mkv
  # pools=none: x265 otherwise prints a warning for every CPU thread
  clip -c:v libx265 -x265-params log-level=none:pools=none -c:a aac hevc-aac.mkv
  # Processing stays off, so the files stay queued and the numbers don't change.
  quiet tdarr-cli library create Sample --folder /media/sample --cache /temp --processing off
fi
quiet tdarr-cli library scan Sample --wait --wait-timeout 60
echo "The sample library is ready, with 3 files"
