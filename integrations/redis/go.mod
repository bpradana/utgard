module github.com/bpradana/utgard/integrations/redis

go 1.26.0

require github.com/redis/go-redis/v9 v9.22.0

require (
	github.com/yuin/gopher-lua v1.1.1 // indirect
	golang.org/x/time v0.15.0 // indirect
)

require (
	github.com/alicebob/miniredis/v2 v2.38.0
	github.com/bpradana/utgard v0.0.0
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	go.uber.org/atomic v1.11.0 // indirect
	golang.org/x/sys v0.30.0 // indirect
)

replace github.com/bpradana/utgard => ../..
