#!/usr/bin/env bash
set -euo pipefail
INPUT="${1:-sample.mp4}"
OUT="${2:-media/sample}"
mkdir -p "$OUT/480p" "$OUT/720p"
for spec in "480p:854:480:900k:96k" "720p:1280:720:1800k:128k"; do
  IFS=: read -r name width height vbit abit <<< "$spec"
  common=(-vf "scale=w=${width}:h=${height}:force_original_aspect_ratio=decrease,pad=${width}:${height}:(ow-iw)/2:(oh-ih)/2"
    -c:v libx264 -preset veryfast -b:v "$vbit" -maxrate "$vbit"
    -bufsize "$(( ${vbit%k} * 2 ))k" -c:a aac -b:a "$abit"
    -hls_time 6 -hls_playlist_type vod
    -hls_segment_filename "$OUT/$name/segment_%03d.ts")
  if [[ -f "$INPUT" ]]; then
    ffmpeg -y -i "$INPUT" "${common[@]}" "$OUT/$name/index.m3u8"
  else
    echo "Входной файл $INPUT не найден: создаю 25-секундный тестовый ролик FFmpeg."
    ffmpeg -y -f lavfi -i "testsrc2=size=1280x720:rate=25" -f lavfi -i "sine=frequency=440:sample_rate=44100" \
      -t 25 "${common[@]}" "$OUT/$name/index.m3u8"
  fi
done
cat > "$OUT/master.m3u8" <<'EOF'
#EXTM3U
#EXT-X-VERSION:3
#EXT-X-STREAM-INF:BANDWIDTH=1100000,RESOLUTION=854x480
480p/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=2200000,RESOLUTION=1280x720
720p/index.m3u8
EOF
echo "HLS создан в $OUT"
