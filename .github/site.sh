#!/bin/sh
# Puts together what is at idelia.cra.st: the app, and the docs in /docs.
# Usage: site.sh APP BUILT_DOCS NEW_FOLDER
set -eu
app=$1 docs=$2 out=$3
mkdir "$out"
cp -r "$app/." "$out"
rm -f "$out"/*.gz # Pages compresses by itself
cp -r "$docs" "$out/docs"

# The docs were at the top, as cra.st/idelia, before, so their old addresses lead to the new ones.
for page in "$docs"/*.html; do
  name=$(basename "$page" .html)
  case $name in index | 404) continue ;; esac
  if [ -e "$out/$name.html" ]; then
    echo "the app and the docs both have $name.html" >&2
    exit 1
  fi
  cat > "$out/$name.html" <<END
<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>idelia: moved</title>
<link rel="canonical" href="docs/$name">
<script>location.replace("docs/$name" + location.hash)</script>
<meta http-equiv="refresh" content="1; url=docs/$name">
<p>This page is now at <a href="docs/$name">docs/$name</a>.</p>
</html>
END
done
