#!/bin/sh
set -eu
TEAMSYNC_ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
if [ "${TEAMSYNC_ALLOW_MIGRATIONS:-no}" != yes ]; then
  echo '未执行迁移。请先确认数据库目标，并显式设置 TEAMSYNC_ALLOW_MIGRATIONS=yes。' >&2
  exit 2
fi
case "${SPRING_PROFILES_ACTIVE:-postgresql}" in
  postgresql|mysql) TEAMSYNC_DB_PROFILE="${SPRING_PROFILES_ACTIVE:-postgresql}" ;;
  *) echo '迁移仅接受 postgresql 或 mysql profile。' >&2; exit 2 ;;
esac
: "${TEAMSYNC_DB_URL:?需要显式设置 TEAMSYNC_DB_URL}"
: "${TEAMSYNC_MIGRATION_USERNAME:?需要迁移账号}"
: "${TEAMSYNC_MIGRATION_PASSWORD:?需要迁移密码}"
exec "$TEAMSYNC_ROOT/scripts/maven.sh" spring-boot:run "-Dspring-boot.run.arguments=--spring.profiles.active=$TEAMSYNC_DB_PROFILE --teamsync.migration-only=true"
