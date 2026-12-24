.PHONY: help dev watch tests test-backend test-frontend lint fmt psql stop db

LOAD_ENV = set -a && . backend/.env && set +a
IN_PG = docker compose exec -T postgres sh -c

help:
	@echo "make watch   start everything with live reload"
	@echo "make dev     start everything without backend reload"
	@echo "make tests   backend and frontend tests"
	@echo "make lint    gofmt, go vet, oxlint and frontend type check"
	@echo "make fmt     format Go and frontend code"
	@echo "make psql    open a shell on the dev database"
	@echo "make stop    stop Postgres, data is kept"

db:
	docker compose up -d --wait postgres

dev: db frontend/node_modules
	$(LOAD_ENV) && mprocs

# Vite reloads by itself, air rebuilds the backend on every .go change.
watch: db frontend/node_modules
	$(LOAD_ENV) && mprocs --names backend,frontend,proxy \
		"cd backend && air" "cd frontend && npm run dev" "cd dev-proxy && node proxy.js"

tests: test-backend test-frontend

# Tests use their own database so dev data stays untouched.
test-backend: db
	$(IN_PG) 'psql -U "$$POSTGRES_USER" -d "$$POSTGRES_DB" -tAc "select datname from pg_database" | grep -qx invoice_test || createdb -U "$$POSTGRES_USER" invoice_test'
	$(LOAD_ENV) && url=$$(echo "$$DATABASE_URL" | sed 's#/[^/?]*?#/invoice_test?#') && \
		docker run --rm --network "container:$$(docker compose ps -q postgres)" \
			-v "$(CURDIR)/backend/migrations:/migrations:ro" \
			migrate/migrate:v4.19.1 -path=/migrations -database="$$url" up && \
		cd backend && TEST_DATABASE_URL="$$url" go test -count=1 ./...

test-frontend: frontend/node_modules
	cd frontend && npm test

lint: frontend/node_modules
	test -z "$$(gofmt -l backend)" || { gofmt -l backend; exit 1; }
	cd backend && go vet ./...
	cd frontend && npm run lint && npx tsc -b

fmt: frontend/node_modules
	gofmt -w backend
	cd frontend && npx prettier --write src vite.config.ts

psql: db
	docker compose exec postgres sh -c 'psql -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"'

stop:
	docker compose stop postgres

frontend/node_modules: frontend/package.json
	cd frontend && npm ci && touch node_modules
