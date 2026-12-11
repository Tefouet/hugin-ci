#!/bin/sh
# Records the real hugin-ci output shown on the homepage, in English and in
# French, into src/data/demo/<lang>/. Run from site/:
#
#   sh scripts/record-demo.sh
#
# It builds hugin-ci from this repository, then plays four scenes in a
# throwaway repository with its own HOME, so your Git config, history and
# hooks are not touched. The only edits made to the output: the temporary
# directory prefix is shortened and the local remote path is replaced by a
# GitHub-like one.
set -eu

site=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/hugin-demo.XXXXXX")
trap 'rm -rf "$work"' EXIT INT TERM

bin="$work/hugin-ci"
(cd "$site/.." && go build -o "$bin" ./cmd/hugin-ci)

GOMODCACHE=$(go env GOMODCACHE)
export GOMODCACHE NO_COLOR=1 GOFLAGS=-modcacherw

clean() {
	sed -E \
		-e 's#/[^ ]*/hugin-ci-run-[0-9]+/#/tmp/hugin-ci-run/#g' \
		-e "s#'\.\./remote\.git'#'github.com:acme/invoice.git'#g" \
		-e 's#^To \.\./remote\.git#To github.com:acme/invoice.git#'
}

# scene <file> <display command> <real command...>: records one command.
scene() {
	out=$1
	shown=$2
	shift 2
	{
		echo "\$ $shown"
		"$@" 2>&1 || true
	} | clean >"$out"
}

record() {
	lang=$1
	locale=$2
	dest="$site/src/data/demo/$lang"
	mkdir -p "$dest"
	root="$work/$lang"
	mkdir -p "$root/home"
	git init -q --bare "$root/remote.git"
	git init -q -b main "$root/demo"
	cd "$root/demo"
	export HOME="$root/home" LANG="$locale" LC_ALL="$locale"
	git remote add origin ../remote.git
	git config user.name Demo
	git config user.email demo@example.com
	git config hook.hugin-ci-commit.event pre-commit
	git config hook.hugin-ci-commit.command "$bin hook pre-commit"
	git config hook.hugin-ci-push.event pre-push
	git config hook.hugin-ci-push.command "$bin hook pre-push"

	cp "$site/scripts/demo/go.mod" "$site/scripts/demo/total.go" "$site/scripts/demo/total_test.go" .
	cp "$site/scripts/demo/discount_v1.go" discount.go
	git add . && git commit -qm "Add invoice totals" >/dev/null 2>&1
	git push -q origin main >/dev/null 2>&1

	# 1. A token slips into a commit. It is random, and the output redacts it.
	token="ghp_$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 36)"
	printf 'package invoice\n\n// Token for the payment API.\nconst apiToken = "%s"\n' "$token" >config.go
	git add config.go
	scene "$dest/commit-blocked.txt" 'git commit -m "Connect the payment API"' git commit -m "Connect the payment API"
	git rm -q --cached config.go
	rm config.go

	# 2. A rounding bug breaks a test: the push is blocked.
	cp "$site/scripts/demo/discount_bug.go" discount.go
	git commit -qam "Round discounts to the nearest cent" >/dev/null 2>&1
	scene "$dest/push-failed.txt" 'git push' git push origin main

	# 3. Fixed: the push goes through.
	cp "$site/scripts/demo/discount_fix.go" discount.go
	git commit -qam "Fix the discount rounding" >/dev/null 2>&1
	scene "$dest/push-passed.txt" 'git push' git push origin main

	# 4. A new function is too complex: the quality gate blocks it.
	cp "$site/scripts/demo/shipping.go" "$site/scripts/demo/shipping_test.go" .
	git add . && git commit -qm "Add shipping costs" >/dev/null 2>&1
	scene "$dest/push-complexity.txt" 'git push' git push origin main
}

record en en_US.UTF-8
record fr fr_FR.UTF-8
echo "recorded into $site/src/data/demo"
