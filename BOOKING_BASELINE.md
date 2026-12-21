# Booking baseline and test guide

## Starting point

HEAD f7e18b138d6940ae73f744ebc05ab5ff289b732f had no Go tests. Three existing
unstaged edits totalled 298 insertions and 24 deletions. Their working-tree SHA-256 values were

    web/static/css/host.css  660A73B74523EEFDEF340CFF2A3D0CA23B496B2E6D78A3DCED47A3B08788981E
    web/static/js/app.js     3FFA9F594A8F490FEAF3322128BAEAA0FB629E7FE2488B6CE7EA703676573069
    web/templates/host.html  6DAB5D55AF087B244E75823983640787A9346D2822D8181AB37AFCBF4D71E4B4

Local Go 1.27.4 windows/amd64, GOTOOLCHAIN auto, no workspace override.
go.mod requests Go 1.27. Module verification passed. Resolved dependencies
include GORM 1.31.2, postgres driver 1.6.3, pgx/v5 5.10.0, x/crypto 0.59.0
and webpush-go 1.4.0. No dependency changes.

The server and internal packages built. Both repository-wide build and test
failed at cmd/preview/main.go:78 because booking.DefaultCatalogRooms was
undefined. The preview now calls catalog.DefaultRooms. Vercel downloads
Go 1.27.1 for Linux amd64 and runs cmd/preview to generate dist. Building
does not verify deployed rendering. Running the generator clears dist.
The tracked GitHub deploy workflow contains only the character h.

## Reproduction

Run from the module root. The first three checks need no database.

    go mod verify
    go build -mod=readonly ./...
    go test -mod=readonly -count=1 ./...
    go vet -mod=readonly -tags "integration,expected" ./...
    go test -mod=readonly -tags integration -count=1 -v ./internal/booking

Use a local Docker engine with Linux containers and a cached postgres:16 image
(tested with Docker 29.9.3). No local PostgreSQL CLI was on PATH.
The integration harness never uses DATABASE_URL or application startup.
Each top-level integration test starts a new container with a random password,
a dynamically assigned loopback port and tmpfs data. It migrates only test
models there, closes the pool and stops the auto-removed container on cleanup.
No host data volumes, external feeds or production credentials are needed.

Characterization coverage includes input rejection, auth challenges, registration,
session reuse, ticket lookup, stored dates and owner, capacity, conflict responses,
manual blocks, inventory statuses, adjacent nights, partial and enclosing overlaps,
and normal host actions. The locking test holds a room row in a third transaction,
observes two blocked FOR UPDATE queries in PostgreSQL, releases the lock and
requires one successful commit, one conflict and one persisted row. It covers
competing direct writers only. The normal suite checks pending holds separately
from visibility. Revisit that policy if competing requests are later allowed.

## Known defects and proposed expectations

Run this separate command to reproduce four failures. Each test asserts the
desired outcome. Move each to regression coverage once its fix is approved.

    go test -mod=readonly -tags "integration,expected" -count=1 -run TestExpectedCorrections -v ./internal/booking

- Missing owner should abort. resolveBookingUserID substitutes the first account.
- A past stay should fail. CreateTicket currently persists it.
- A pending hold should appear on the calendar while it prevents creation.
  The GET handler currently reads only accepted and confirmed bookings.
- Acceptance should recheck inventory. UpdateBookingStatus accepts a request
  even after a host block has been added for the same dates.

## iCal import and inventory boundaries

cmd/server reads BOOKING_ICS_FEEDS as comma-separated numeric room ID=URL pairs.
Invalid IDs and empty URLs are skipped. The server starts internal/ical.Syncer
in a goroutine when configured. It polls immediately, then every 15 minutes.
Feeds are fetched sequentially with a 15-second HTTP timeout. Per-feed errors
are logged and the loop continues. There is no outbound channel update here.

sync.go parses VEVENT entries with a positive DTSTART to DTEND range. Dates
use Europe/Tirane with UTC fallback. Property parameters such as TZID are
stripped. The importer stores DTEND directly. Missing UIDs get a synthetic key
from room and dates. Each booking_com AvailabilityBlock is independently
upserted by external_uid, updating dates and updated_at. The model declares
only a non-unique index, so the conflict target needs verification against
the deployed schema. A UID shared across rooms or channels can collide.

The importer does not reconcile vanished events, process cancellation status
or expand recurring events. A failed import can leave a partially updated feed.
No shared room-lock protocol coordinates imports, manual blocks, acceptance
and direct creation. No live feed or deployed schema was accessed.

Direct stays use [check-in, check-out). Both CreateTicket and app.js currently
include a block's final date. An exclusive feed DTEND could therefore cost
an extra night. Manual block intent needs confirmation before normalizing
boundaries. The calendar also disables unavailable dates as checkout choices.

For future consolidation, define one inventory policy for all readers and
writers, including hold lifetime, channel identity, date conversion, conflict
handling and reconciliation after a complete successful fetch. Keep source
identity and distinguish external changes from manual blocks. Verify concurrent
cross-channel writes against PostgreSQL before changing production behavior.

## Phase 2A update

The four failures above describe the Phase 1 baseline. Only
calendar_matches_pending_hold remains in TestExpectedCorrections. Visibility
is deferred to Phase 2B. Missing owners, past dates and acceptance over a new
block now have passing integration tests in TestInventoryCorrections.

Active direct creation, block changes and status updates serialize on the room
row before inventory checks. Acceptance locks and re-reads the booking after
the room lock, excludes that booking alone and checks all pending, accepted
and confirmed stays plus stored blocks. Manual blocks may overlap pending
requests, preventing their acceptance, but cannot overlap committed stays.
The end date of stored blocks remains inclusive. No external writer has joined
this protocol yet. The legacy unused paths remain outside this guarantee.

TestInventoryWriters checks lock waits and committed outcomes for six operation
orders. TestHotelMidnight checks winter and summer dates in Europe/Tirane.
