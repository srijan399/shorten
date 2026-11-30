delete-data-db:
	docker compose down -v
	@echo "Database services stopped and deletes existing data"

stop-db:
	docker compose down
	@echo "Database services stopped but persists data"

