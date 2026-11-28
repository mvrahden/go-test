// A fixture module a stop is tested on: one package's process ends by itself, one waits for the stop and one sleeps through it.
module gotest.stopkeeps

go 1.26.0

replace github.com/mvrahden/go-test => ../../..

require github.com/mvrahden/go-test v0.0.0-00010101000000-000000000000
