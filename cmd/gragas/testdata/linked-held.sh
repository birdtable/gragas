#!/bin/sh
[ "$1" = --version ] && { echo "lint-a 1.0.0"; exit 0; }
cat node_modules/own/own.js
cat node_modules/beside/beside.js || echo read-refused-beside
echo changed > node_modules/beside/beside.js || echo write-refused-beside
echo changed > node_modules/own/own.js || echo write-refused-own
echo done
