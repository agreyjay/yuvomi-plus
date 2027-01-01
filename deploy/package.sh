#!/bin/sh
set -eu
mkdir -p dist
rm -f dist/zone-cleaning.zip
(cd modules && zip -X ../dist/zone-cleaning.zip zone-cleaning/module.json zone-cleaning/*.js zone-cleaning/style.css)
unzip -t dist/zone-cleaning.zip
