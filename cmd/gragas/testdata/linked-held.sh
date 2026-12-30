#!/bin/sh
if [ "$1" = --version ]; then echo "lint-a 1.0.0"; exit 0; fi
cat node_modules/own/own.js
cat node_modules/beside/beside.js || echo read-refused-beside
echo changed > node_modules/beside/beside.js || echo write-refused-beside
echo changed > node_modules/own/own.js || echo write-refused-own
echo done
