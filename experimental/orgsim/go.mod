module github.com/bpradana/utgard/experimental/orgsim

go 1.26.0

require (
	github.com/bpradana/utgard v0.0.0
	github.com/brianvoe/gofakeit/v7 v7.20.8
	go.yaml.in/yaml/v3 v3.0.4
)

require golang.org/x/time v0.15.0 // indirect

replace github.com/bpradana/utgard => ../..
