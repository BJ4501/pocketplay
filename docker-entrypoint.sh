#!/bin/sh
set -e

# 若以 root 启动，根据 PUID/PGID（默认 1000:1000）修正数据目录权限并降权运行；
# 若已通过 docker --user 指定非 root 身份，则直接启动服务。
if [ "$(id -u)" = "0" ]; then
    PUID="${PUID:-1000}"
    PGID="${PGID:-1000}"

    mkdir -p /app/data
    chown -R "${PUID}:${PGID}" /app/data

    # 若 UPLOAD_DIR 指向 /app/data 以外的绝对路径，也一并确保可写
    case "${UPLOAD_DIR:-}" in
        /*)
            mkdir -p "${UPLOAD_DIR}"
            chown -R "${PUID}:${PGID}" "${UPLOAD_DIR}"
            ;;
    esac

    exec su-exec "${PUID}:${PGID}" ./pocketplay-server "$@"
fi

exec ./pocketplay-server "$@"
