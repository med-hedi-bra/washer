.PHONY: up down logs build vet reset seed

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
