#!/bin/sh
set -eu
mkdir -p dist
for folder in modules/*/; do
  id=$(basename "$folder")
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
