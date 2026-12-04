#!/bin/sh
# Model-check the shared Binance ban-file protocol. Needs Java 11+ and tla2tools.jar (TLC):
#   curl -sSLO https://github.com/tlaplus/tlaplus/releases/download/v1.8.0/tla2tools.jar
# usage: ./run.sh /path/to/tla2tools.jar
JAR=${1:-tla2tools.jar}
for c in old old_shrink gofixed gofixed_calls allfixed allfixed_T5; do
  echo "== BanFile_$c.cfg"
  java -XX:+UseParallelGC -cp "$JAR" tlc2.TLC -workers 2 -deadlock -config BanFile_$c.cfg -metadir "${TMPDIR:-/tmp}/tlc-banfile-$c" BanFile.tla \
    | grep -E "violated|No error|distinct states"
done
