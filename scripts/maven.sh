#!/bin/sh
set -eu
TEAMSYNC_ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
if [ -x "$TEAMSYNC_ROOT/.tools/jdk-21/Contents/Home/bin/java" ]; then
  JAVA_HOME="$TEAMSYNC_ROOT/.tools/jdk-21/Contents/Home"
elif [ -x "$TEAMSYNC_ROOT/.tools/jdk-21/bin/java" ]; then
  JAVA_HOME="$TEAMSYNC_ROOT/.tools/jdk-21"
elif [ -z "${JAVA_HOME:-}" ] && [ -x /usr/libexec/java_home ]; then
  JAVA_HOME=$(/usr/libexec/java_home -v 21 2>/dev/null || true)
fi
if [ -z "${JAVA_HOME:-}" ] || [ ! -x "$JAVA_HOME/bin/java" ]; then
  echo '需要 Java 21 或更高版本。请设置 JAVA_HOME，或将项目专用 JDK 放入 .tools/jdk-21。' >&2
  exit 2
fi
export JAVA_HOME
PATH="$JAVA_HOME/bin:$PATH"
export PATH
if [ -x "$TEAMSYNC_ROOT/backend/mvnw" ]; then
  TEAMSYNC_MVN="$TEAMSYNC_ROOT/backend/mvnw"
elif [ -x "$TEAMSYNC_ROOT/.tools/maven/bin/mvn" ]; then
  TEAMSYNC_MVN="$TEAMSYNC_ROOT/.tools/maven/bin/mvn"
else
  echo '缺少 Maven Wrapper，请安装 Maven 3.9+ 后生成 wrapper。' >&2
  exit 2
fi
exec "$TEAMSYNC_MVN" --no-transfer-progress -s "$TEAMSYNC_ROOT/backend/.mvn/settings.xml" -Dmaven.repo.local="$TEAMSYNC_ROOT/.tools/m2" -f "$TEAMSYNC_ROOT/backend/pom.xml" "$@"
