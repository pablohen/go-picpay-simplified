.PHONY: sqlc swag run test dev

# Air (live reload): go install github.com/air-verse/air@latest
dev:
	air -c .air.toml

sqlc:
	sqlc generate

swag:
	swag init -g cmd/server/main.go -o docs --parseDependency --parseInternal

run:
	go run ./cmd/server

test:
	go test -race ./...
