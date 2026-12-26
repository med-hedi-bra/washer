.PHONY: up down logs build vet test reset seed

up:       ## build and start db + api in Docker
	docker compose up -d --build

down:     ## stop everything (keeps data)
	docker compose down

reset:    ## stop everything and wipe the database
	docker compose down -v

seed:     ## sample data for one user: make seed EMAIL=you@gmail.com (safe to run again)
	scripts/seed.sh $(EMAIL)

logs:
	docker compose logs -f api

build:
	docker compose build api

vet:
	docker compose run --rm api-dev go vet ./...

test:     ## run the Go tests against a fresh washer_test database (your data is not touched)
	docker compose up -d --wait db
	docker compose exec -T db psql -U washer -q -c 'DROP DATABASE IF EXISTS washer_test WITH (FORCE)' -c 'CREATE DATABASE washer_test'
	docker compose run --rm -e TEST_DATABASE_URL='postgres://washer:washer@db:5432/washer_test?sslmode=disable' api-dev go test ./...
