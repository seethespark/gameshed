#!/bin/sh
# Assembles index.html. The CONFIG block at the top of game.js is lifted above the
# weights so that the tunable numbers are the first thing anyone finds in the page.
set -e
cd "$(dirname "$0")"
src=${SRC:-.}
out=${OUT:-index.html}
{
  sed -e '/<!--SHED-->/{' -e 's/<!--SHED-->//' -e 'r shed.svg' -e '}' head.html
  printf '"use strict";\n'
  sed -n '1,/^\/\/ END CONFIG/p' game.js
  cat "$src/scraps.js" "$src/judge.js" together.js
  sed '1,/^\/\/ END CONFIG/d' game.js
  printf '</script>\n</body>\n</html>\n'
} > "$out"
# A name declared twice across the parts would only show as a blank page, so check here.
if command -v node >/dev/null; then
  node -e 'new Function(require("fs").readFileSync(process.argv[1], "utf8").split("<script>")[1].split("</script>")[0])' "./$out"
fi
wc -c "$out"
