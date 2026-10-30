.PHONY: build run

build:
# Ye Go compiler ko bolta hai: "./cmd/api folder me jo main.go hai,
#  usko compile karke bin folder me 'api' naam ki executable file bana do".   
	@go build -o bin/api ./cmd/api

run: build
	@./bin/api

migrate-up:
	@go run ./cmd/migrate up

migrate-down:
	@go run ./cmd/migrate down
 