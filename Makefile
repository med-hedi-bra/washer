.PHONY: up down logs build vet reset

up:       ## build and start db + api in Docker
	docker compose up -d --build

down:     ## stop everything (keeps data)
	docker compose down

reset:    ## stop everything and wipe the database
	docker compose down -v

logs:
	docker compose logs -f api

build:
	docker compose build api

vet:
	docker compose run --rm api-dev go vet ./...
