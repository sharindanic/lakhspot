#!/bin/sh
# Downloads the on-device plate detector once and checks its fingerprint.
# Model: YOLOv9-t 640 licence-plate detector from ankandrew/open-image-models
# (repository licence: MIT). See README "Plate detector" for details.
set -eu
cd "$(dirname "$0")/.."
DEST="web/public/models/plate-detector.onnx"
URL="https://github.com/ankandrew/open-image-models/releases/download/assets/yolo-v9-t-640-license-plates-end2end.onnx"
SHA="c3c1026ca7d0585dd88084d68182dd897113712fa734ae1557ca70174440c076"
mkdir -p "$(dirname "$DEST")"
if [ -f "$DEST" ] && [ "$(shasum -a 256 "$DEST" | cut -d' ' -f1)" = "$SHA" ]; then
  echo "Plate detector already present."
  exit 0
fi
curl -fL --max-time 300 -o "$DEST.part" "$URL"
GOT="$(shasum -a 256 "$DEST.part" | cut -d' ' -f1)"

if [ "$GOT" != "$SHA" ]; then
  rm -f "$DEST.part"
  echo "Checksum mismatch for the plate detector; refusing to use it." >&2
  exit 1
fi
mv "$DEST.part" "$DEST"
echo "Plate detector saved to $DEST"
