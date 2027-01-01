#!/bin/sh
set -eu
mkdir -p dist
for id in yuvomi-plus zone-cleaning expenses; do
  rm -f "dist/$id.zip"
  (
    cd modules
    set -- "$id/module.json" "$id"/*.js
    if [ -f "$id/style.css" ]; then set -- "$@" "$id/style.css"; fi
    if [ -d "$id/locales" ]; then set -- "$@" "$id"/locales/*.json; fi
    zip -X "../dist/$id.zip" "$@"
  )
  unzip -t "dist/$id.zip"
done
