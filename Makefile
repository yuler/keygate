.PHONY: tidy test web build run docker

tidy:
	go mod tidy

test:
	go test ./...

web:
	cd web && pnpm install && pnpm build
	rm -rf cmd/keygate/webdist
	mkdir -p cmd/keygate/webdist
	cp -R web/dist/. cmd/keygate/webdist/

build: web
	CGO_ENABLED=0 go build -o bin/keygate ./cmd/keygate

run:
	@mkdir -p data
	KEYGATE_ADMIN_TOKEN=$${KEYGATE_ADMIN_TOKEN:-dev-admin-token-change-me} \
	KEYGATE_SECRET_KEY=$${KEYGATE_SECRET_KEY:-dev-secret-change-me-32bytes!!} \
	KEYGATE_DB_PATH=$${KEYGATE_DB_PATH:-./data/keygate.db} \
	./bin/keygate

docker:
	docker compose build
