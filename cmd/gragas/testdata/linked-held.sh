#!/bin/sh
if [ "$1" = --version ]; then echo "lint-a 1.0.0"; exit 0; fi
if read -r line < node_modules/own/own.js; then echo "$line"; fi
if read -r line < node_modules/beside/beside.js; then echo "$line"; else echo read-refused-beside; fi
echo changed > node_modules/beside/beside.js || echo write-refused-beside
echo changed > node_modules/own/own.js || echo write-refused-own
echo done
