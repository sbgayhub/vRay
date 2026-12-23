#!/bin/sh
# 当 go.mod 中的 mygo 偏离固定稳定版本时使检查失败。
#
# mygoicons v0.5.0 声明了预发布版 mygo v1.0.0-beta.12，而 CrychicUI
# 使用稳定版 mygo v0.x；go.mod 通过 replace 将 mygo 锁定到最新的
# 稳定版 v0.11.1，避免 `go mod tidy` 将其切到预发布版导致编译失败。
# 每次 tidy 后都要运行。
set -eu

want="v0.11.1"
got="$(go list -m -f '{{if .Replace}}{{.Replace.Version}}{{else}}{{.Version}}{{end}}' github.com/egoist/mygo)"

if [ "$got" != "$want" ]; then
	echo "mygo is $got, want $want (go.mod pins the stable mygo via replace)" >&2
	echo "fix: go get github.com/egoist/mygo@$want and keep the replace directive to $want" >&2
	exit 1
fi

echo "mygo $got"
