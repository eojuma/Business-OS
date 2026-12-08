# Locations and stock transfers

Stock is tracked per location. A business can hold stock in shops, stores or
warehouses and transfer quantities between them.

## Default location

Every existing business is backfilled with one default `Main store` during the
migration. Newly created businesses receive a default location automatically.
Every stock level, movement, sale, purchase and return carries a `location_id`.

## Scoping

- Inventory levels, low-stock lists and movements can be filtered by location.
- Sales and purchases record the location where stock leaves or arrives.
- Returns restock the original sale location.
- Reports, finance summaries and analytics accept a `location_id` filter.
- The dashboard has a location selector; screens use the selected location.

## Transfers

A transfer writes a `stock_transfers` header and a paired `transfer_out` /
`transfer_in` movement per item. The whole request runs in one transaction:
source stock is locked and verified, both levels are updated, and any failure
rolls back the header and both movements.

## Locations

Locations are soft-disabled rather than hard-deleted. The default location and
the last active location cannot be disabled. Stock and documents remain linked
to disabled locations for history.
