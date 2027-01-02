module github.com/bpradana/utgard/adapters/echo

go 1.26.0

require github.com/labstack/echo/v5 v5.5.0

require (
	github.com/bpradana/utgard v0.0.0
	golang.org/x/time v0.15.0 // indirect
)

replace github.com/bpradana/utgard => ../..
