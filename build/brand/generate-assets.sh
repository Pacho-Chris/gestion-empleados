#!/usr/bin/env bash
# Regenera los assets derivados del icono y la marca a partir de los SVG de build/brand.
# Requiere: rsvg-convert, ImageMagick (magick) y wails3.
set -euo pipefail

cd "$(dirname "$0")/../.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Icono maestro y derivados de escritorio
rsvg-convert -w 1024 -h 1024 build/brand/appicon.svg -o build/appicon.png
(cd build && wails3 generate icons -input appicon.png -macfilename darwin/icons.icns -windowsfilename windows/icon.ico)

mkdir -p build/linux/icons
rsvg-convert -w 512 -h 512 build/brand/appicon.svg -o build/linux/icons/gestion-empleados-512.png

# Favicons
rsvg-convert -w 512 -h 512 build/brand/appicon.svg -o "$tmp/favicon.png"
magick "$tmp/favicon.png" -define icon:auto-resize=48,32,16 "$tmp/favicon.ico"
cp "$tmp/favicon.ico" frontend/public/favicon.ico
cp "$tmp/favicon.ico" internal/portal/static/favicon.ico
cp build/brand/appicon.svg frontend/public/favicon.svg
cp build/brand/appicon.svg internal/portal/static/favicon.svg
cp build/brand/appicon.svg internal/portal/static/brand-icon.svg
cp build/brand/brand-mark.svg frontend/public/brand-mark.svg

# Graficos del instalador de Windows (BMP de 24 bits)
mkdir -p build/windows/nsis/resources
rsvg-convert -w 164 -h 314 build/brand/installer-welcome.svg -o "$tmp/welcome.png"
rsvg-convert -w 150 -h 57 build/brand/installer-header.svg -o "$tmp/header.png"
magick "$tmp/welcome.png" -alpha off -type TrueColor BMP3:build/windows/nsis/resources/welcome.bmp
magick "$tmp/header.png" -alpha off -type TrueColor BMP3:build/windows/nsis/resources/header.bmp

# Fondo del DMG de macOS
rsvg-convert -w 540 -h 380 build/brand/dmg-background.svg -o build/darwin/dmg-background.png
