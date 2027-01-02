#!/bin/sh
# Encode one test clip in the local Tdarr. Runs inside its container: see `task dev:encode`.
set -eu

export TDARR_API_KEY="${seededApiKey:?}"

case "$CLIP_SECONDS" in
"" | 0* | *[!0-9]*)
  echo "ERROR: SECONDS must be a whole number above 0, got '$CLIP_SECONDS'" >&2
  exit 2
  ;;
esac

workers=$(tdarr-cli worker list)
if echo "$workers" | grep -q '"_id"'; then
  echo "ERROR: an encode is already running. Wait for it to finish, or start again with: task dev:down dev:up" >&2
  exit 1
fi

# Show a command's output only if it fails.
quiet() {
  out=$("$@" 2>&1) || {
    echo "$out" >&2
    exit 1
  }
}

# Start from a new clip and library each time: the last run left an encoded file behind.
if tdarr-cli library get Encode >/dev/null 2>&1; then
  quiet tdarr-cli library delete Encode --yes
fi
rm -rf /media/encode
mkdir -p /media/encode
# This script runs as root, but Tdarr runs as abc and has to replace the clip with its result.
chown abc:abc /media/encode
cd /media/encode
ffmpeg -nostdin -v error -y -f lavfi -i "testsrc2=size=320x180:rate=10:duration=$CLIP_SECONDS" \
  -f lavfi -i "sine=duration=$CLIP_SECONDS" -c:v libx264 -c:a aac clip.mp4

# Otherwise the result waits for someone to approve it in the web UI.
quiet tdarr-cli settings set autoAcceptTranscodes=true

quiet tdarr-cli library create Encode --folder /media/encode --cache /temp --mode basic
# -re reads the clip at normal speed, so the encode takes as long as the clip on any computer.
quiet tdarr-cli library basic set Encode --encoder ffmpeg --container .mkv \
  --args "-re, -map 0 -c:v libx265 -c:a copy"
# These are the codecs to skip. By default that is h264, which the clip uses.
quiet tdarr-cli library codec set Encode video h264 off
quiet tdarr-cli library codec set Encode video hevc on

quiet tdarr-cli worker limit "${nodeName:?}" transcodecpu 1
quiet tdarr-cli library scan Encode --wait --wait-timeout 60

# Wait for the encode to start, so a failure shows here and a second run can tell it is busy.
tries=0
until tdarr-cli worker list 2>/dev/null | grep -q '"_id"'; do
  tries=$((tries + 1))
  if [ "$tries" -ge 60 ]; then
    echo "ERROR: the encode didn't start within 30 seconds. Look at http://localhost:18265" >&2
    exit 1
  fi
  sleep 0.5
done
echo "Encoding a clip for about $CLIP_SECONDS seconds"
