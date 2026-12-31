module github.com/pable/cs-demo-viewer

go 1.24.9

require (
	github.com/markus-wa/demoinfocs-golang/v5 v5.3.0
	github.com/pable/csraw v0.0.0
)

require (
	github.com/andybalholm/brotli v1.1.1 // indirect
	github.com/golang/geo v0.0.0-20230421003525-6adc56603217 // indirect
	github.com/golang/snappy v1.0.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/compress v1.17.9 // indirect
	github.com/markus-wa/go-unassert v0.1.3 // indirect
	github.com/markus-wa/gobitread v0.2.5-0.20241202000432-3c3e0bc797c6 // indirect
	github.com/markus-wa/godispatch v1.4.1 // indirect
	github.com/markus-wa/ice-cipher-go v0.0.0-20230901094113-348096939ba7 // indirect
	github.com/markus-wa/quickhull-go/v2 v2.2.0 // indirect
	github.com/oklog/ulid/v2 v2.1.1 // indirect
	github.com/parquet-go/bitpack v1.0.0 // indirect
	github.com/parquet-go/jsonlite v1.0.0 // indirect
	github.com/parquet-go/parquet-go v0.29.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.21 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/twpayne/go-geom v1.6.1 // indirect
	golang.org/x/exp v0.0.0-20230817173708-d852ddb80c63 // indirect
	golang.org/x/sys v0.38.0 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
)

// The CSRaw format module has no remote: it is the checkout next to this one.
replace github.com/pable/csraw => ../csraw
