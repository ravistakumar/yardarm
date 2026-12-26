module github.com/ravistakumar/yardarm/examples/cobra

go 1.25.0

require (
	github.com/ravistakumar/yardarm v0.0.0-00010101000000-000000000000
	github.com/spf13/cobra v1.10.2
	github.com/spf13/pflag v1.1.0
)

require github.com/inconshreveable/mousetrap v1.1.0 // indirect

replace github.com/ravistakumar/yardarm => ../..
