#!/bin/sh
# Makes the app's icon files from docs/icon after changing those, with
# ImageMagick (and its librsvg). The results are committed, builds only use them.
set -eu
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
magick -background none -density 288 docs/icon/icon.svg -resize 2048x2048 "$work/big.png"
magick -background none -density 288 docs/icon/icon-small.svg -resize 1280x1280 "$work/small.png"
# icon-small is drawn on a 16 px grid, for the sizes where the other blurs.
for s in 16 20 80; do
	magick "$work/small.png" -filter Box -resize "${s}x$s" -strip "PNG32:$work/$s.png"
done
for s in 24 32 48 64 128 256 512 1024; do
	magick "$work/big.png" -filter Lanczos -resize "${s}x$s" -strip "PNG32:$work/$s.png"
done
cp "$work/512.png" mcc-gui/Icon.png
cp "$work/80.png" mcc-gui/Icon-small.png # scales evenly to 16 and 20
(cd "$work" && magick 16.png 20.png 24.png 32.png 48.png 64.png 128.png 256.png icon.ico)
cp "$work/icon.ico" mcc-gui/Icon.ico
python3 - "$work" mcc-gui/Icon.icns <<-'EOF'
	import struct, sys
	kinds = {b'ic11': 32, b'ic12': 64, b'ic07': 128, b'ic08': 256, b'ic09': 512, b'ic10': 1024}
	out = b''
	for kind, size in kinds.items():
	    png = open(f'{sys.argv[1]}/{size}.png', 'rb').read()
	    out += kind + struct.pack('>I', len(png) + 8) + png
	open(sys.argv[2], 'wb').write(b'icns' + struct.pack('>I', len(out) + 8) + out)
EOF
