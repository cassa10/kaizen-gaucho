#!/bin/sh
# Gate de cobertura: 100% de líneas en domain y app. Sin statements (E1) pasa.
# POSIX sh: corre igual en bash y en la imagen alpine.
set -eu

profile=$(mktemp)
trap 'rm -f "$profile"' EXIT

go test -coverprofile="$profile" ./internal/domain/... ./internal/app/...

# Sin archivos de test no hay statements que medir.
if ! grep -qv '^mode:' "$profile" 2>/dev/null; then
	echo "domain/app: sin statements, cobertura OK"
	exit 0
fi

funcs=$(go tool cover -func="$profile")
below=$(printf '%s\n' "$funcs" | awk '!/^total:/ && $NF != "100.0%"')
if [ -n "$below" ]; then
	printf '%s\n' "$below"
	echo "cobertura por debajo de 100% en domain/app" >&2
	exit 1
fi
echo "domain/app: cobertura 100%"
