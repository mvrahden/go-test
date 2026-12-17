#!/bin/sh
# Run from a checkout. Only the disposable clone's test file changes.
set -eu
root=$(CDPATH='' cd "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
tmp=$(CDPATH='' cd "$tmp" && pwd)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
git clone --quiet --no-local --depth=1 "$root" "$tmp/demo"
cd "$tmp/demo"
# Show the local warning even when the caller has CI set.
export GOTEST_AGENT=0 GOTEST_CI=0
go run ./cmd/gotest spec ./examples/cart/
file=examples/cart/suite_test.go
echo 'Removing the check on the total and relaxing the check on the line total'
sed -e '/gotest[.]Equal(t, 4[.]50, c[.]cart[.]Total())/d' \
    -e 's/gotest[.]Equal(t, 3[.]00, c[.]cart[.]Total())/gotest.GreaterOrEqual(t, c.cart.Total(), 0.0)/' \
    "$file" > "$tmp/edited"
if ! grep -Fq 'gotest.GreaterOrEqual(t, c.cart.Total(), 0.0)' "$tmp/edited" ||
   ! grep -Fq 'gotest.Equal(t, 4.50, c.cart.Total())' "$file"; then
    echo 'The cart example has changed. Check the two price assertions.' >&2
    exit 1
fi
mv "$tmp/edited" "$file"
git --no-pager diff -- "$file"
go run ./cmd/gotest ./examples/cart/
go run ./cmd/gotest audit --base=HEAD --run ./examples/cart/
