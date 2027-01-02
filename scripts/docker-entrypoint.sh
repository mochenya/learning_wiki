#!/bin/sh
set -eu

if [ "$#" -ge 3 ] && [ "$1" = "learningwiki" ] && [ "$2" = "mcp" ] && [ "$3" = "http" ]; then
	if [ -z "${LEARNINGWIKI_CONFIG:-}" ] && [ -f /etc/learningwiki/config.toml ]; then
		export LEARNINGWIKI_CONFIG=/etc/learningwiki/config.toml
	fi

	if [ -z "${LEARNINGWIKI_CONFIG:-}" ]; then
		: "${LEARNINGWIKI_LISTEN:=0.0.0.0:8765}"
		: "${LEARNINGWIKI_WEB_ENABLED:=true}"
		export LEARNINGWIKI_LISTEN LEARNINGWIKI_WEB_ENABLED
		# 仅未声明时注入默认私网段；显式设空可关闭转发头信任。
		if [ -z "${LEARNINGWIKI_TRUSTED_PROXIES+x}" ]; then
			export LEARNINGWIKI_TRUSTED_PROXIES="127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"
		fi
	fi

	learningwiki init >/dev/null
fi

exec "$@"
