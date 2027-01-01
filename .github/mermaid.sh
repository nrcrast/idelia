#!/bin/sh
# Gets Mermaid, which draws the docs' diagrams. The docs serve it themselves: they load nothing from elsewhere.
set -eu
to=$(dirname "$0")/../docs/assets/mermaid.min.js
sum=581ed7d74bd9048d0e3a91363927d72ef22942d7722546b27f7cc29e35390eb8
if [ ! -f "$to" ]; then
  curl -fsSL --retry 3 -o "$to.part" https://cdn.jsdelivr.net/npm/mermaid@11.17.2/dist/mermaid.min.js
  mv "$to.part" "$to"
fi
if [ "$(openssl dgst -sha256 -r "$to" | cut -d' ' -f1)" != "$sum" ]; then
  rm "$to"
  echo "Mermaid isn't the file that was expected" >&2
  exit 1
fi
