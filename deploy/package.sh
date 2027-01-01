#!/bin/sh
set -eu
mkdir -p dist
rm -f dist/yuvomi-plus.zip
(cd modules && zip -X ../dist/yuvomi-plus.zip yuvomi-plus/module.json yuvomi-plus/*.js yuvomi-plus/style.css yuvomi-plus/locales/en.json)
unzip -t dist/yuvomi-plus.zip
