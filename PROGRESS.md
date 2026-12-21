# Kekezi implementation log

## Live reservation management and notifications

- The interrupted attempt ended before its first command executed. Existing history, locking, verification, push subscription storage, VAPID dispatch and service worker were retained. The inspected local development tables had no orphaned booking events or push jobs. No migration or write was applied to that database.
- Added transactional PostgreSQL notifications, host-only SSE and automatic resynchronization. The overview, open popup, filters, stay details, history, block list and calendar now update without navigating away. The original host forms remain available.
- Added the reservation_mails queue keyed by booking event. The worker sends status mail to the verified customer account after commit. Added device renewal, duplicate event suppression, dates and stay reference in push alerts, stale retry handling and delivery warnings.
- Tested with disposable PostgreSQL, authenticated local SMTP, encrypted mock push transport and Edge desktop/mobile emulation. Two open dashboards tracked new requests, acceptance, cancellation, decline and calendar availability. Offline reconnect, expired endpoints, rollback, status email rejection/retry and simulated Edge push deduplication were exercised.
- The generated local VAPID pair was tested using environment variables in a disposable server. Load the pair into the intended server configuration and supply the operator contact as described in README.md. Physical phone delivery, lock-screen behavior and tap-through, external SMTP delivery of status messages, production migration and deployment remain unverified.

## SMTP sender and verification checks

- SMTP_FROM and optional SMTP_FROM_NAME control outgoing identity independently of HOST_EMAIL, SMTP_USER and the submitted customer email. Added sender configuration validation and a domain-boundary filter for known temporary inboxes. Preserved mandatory verification, expiry, rate limits and resend cooldown.
- Tested authenticated loopback SMTP envelopes and message headers for Yahoo, Outlook, Proton Mail and Vivaldi recipient domains. A simulated SMTP rejection left the account unverified. Tested cooldown, resend, verification, replay and the reservation flow in isolated PostgreSQL and Edge. No live credentials were supplied or customer mail sent externally. See README.md for local setup and real inbox checks.

## Public booking prices and travel pages

- Read-only inspection of the local hotel database found six units with the previous schedules, four bookings and no price snapshots. No changes were made to that database. Apply internal/database/room_rates.sql once before opening existing installations to new bookings. See README.md for the backup and rollout procedure. Check any custom schedules separately.
- The new quote endpoint and locked booking writer share one occupancy-rate calculation. Booking price fields are nullable cents. Old reservations retain unknown prices. The site requires dates and guest count, clears outdated quotes, compares the reviewed total on submission and shows saved prices on the ticket and My Stay.
- Removed homepage quick links only, refined planning and motion, and expanded the old-town description. Verified local context against the Gjirokastra monuments guide and the hotel's listed Obelisku address. Licensed images of the fortress, Zekate House and Tepelenë have source and licence links in their captions.
- Passed Go build, tagged vet, gofmt check, standard, integration and expected tests, tagged race detector, JavaScript syntax, temporary static preview and Edge smoke. All 18 occupancy tiers were checked on disposable PostgreSQL, including repeat upgrade, preserving a custom rate, rate revalidation and unchanged historical totals. Browser checks at 1366 and 375 pixels covered date changes, guest changes, hidden initial prices, registration to a matching ticket, mobile navigation, guide images, metadata and reduced motion. External HTTPS assets were disabled in smoke. Device measurements, remote CI and production rollout remain unverified.

## Public website refinement · 21 December 2026

- Compared the homepage with the pre-dashboard snapshot and Git revisions 889cffe and 1b3db3c. Recovered the stone heritage line and the four About the Hotel passages on location, rooms, meals and terrace services. Preserved the editable introduction, policies, address, contact links, facilities, carousel photographs and arrival map. Corrected the mismatched planning section tag.
- Added public.css and public.js for public navigation, responsive photography, typography, focus handling, motion preferences and one-time reveals. Room listings and galleries use the existing room data. Guides keep the original editorial content and links, identify the shared bazaar photograph, and include map links and JSON-LD from their guide data.
- Local Go build, standard and tagged integration/expected tests, preview generation, syntax checks and Edge smoke tests passed. Desktop 1366 and mobile 375 covered navigation, restored text, hero shrink, reduced motion, galleries, amenities, booking access and four guide metadata checks. Reviewed screenshots and refined mobile indicators and desktop room layout. Optional PUBLIC_SCREENSHOTS points to an empty local directory for smoke captures with TEST_BROWSER set.
- Browser checks use test hotel data, emulation and blocked external HTTPS assets. Live tile and font delivery, physical phones, real-device animation performance and search indexing remain unverified. No host, booking, authentication or database changes in this increment.

## Mobile management and verification

### Local verification on 21 December 2026

- Go 1.27.4 windows/amd64, Node 24.22.1, MinGW GCC 15.2.0 and disposable PostgreSQL 16. Module verification, formatting, Windows build, CGO-disabled Linux amd64 build, tagged vet, standard tests, combined integration and expected tests, combined race tests, JavaScript syntax, static preview and git diff --check passed. No files missing from the pre-phase snapshot.
- The active host screens share the Go backend. Desktop Edge and 390 by 844 mobile emulation covered guest and management flows. Simulated browser location, local SMTP and an encrypted mock push endpoint were used. The browser test stops the disposable app to check failed writes and offline fallback.
- Approved changes cover additive GORM fields and tables plus 15-minute verification and 24-hour pending holds. The signup challenge is now neutral for existing and new addresses. Unverified legacy customers must request a link. Legacy undated pending holds need operator review. Ageing, capacity and concurrent host decisions have regression coverage.
- No production writes or deployment. Before rollout, follow README.md for staging review, database backups, proxy limits, HTTPS, SMTP sender and VAPID keys. Verify real delivery, installation, lock-screen deep links, camera and map behavior on physical devices. No live Booking.com credentials were supplied. The later live reservation update supersedes the original manual refresh requirement. Earlier results below describe earlier increments.

### Implementation notes
- Edge completed a real registration with local SMTP through a pending ticket, tested a mobile calendar block, saved a compressed photograph and checked offline behavior after terminating only the test server. External HTTPS assets blocked for this repeatable run.
- Passed encrypted Web Push transport simulation, HTTP 503 retry and HTTP 410 cleanup, competing decisions, guest capacity guard, token rotation and hold expiry.
- Separate snapshot of the working tree taken before changes. Read-only local review showed four bookings, two accounts and no stored images. No changes to that database.
- CLion MinGW GCC 15.2.0 successfully ran the initial iCal race test. First Edge run passed guest calendar, travel tips, host panel and HTTP photo, SMTP and registration checks. Added transactional status history, timed holds, push queue, hotel settings, responsive management views and offline fallback.

## Baseline
- Preserved prior changes and locking tests. Go 1.27.4, PostgreSQL 16.
- Read-only local review before migration: six active rooms, two accepted, one cancelled, one declined, zero active overlaps or availability blocks. User and room FKs present. Ticket tokens and external_uid uniquely indexed locally. No ticket_messages table. Production schema unknown.
- Plan: nullable booking contact and request snapshots via existing AutoMigrate on application startup. No backfill or changes to existing rows. Verify in disposable PostgreSQL only.
- Inventory lifecycle and pending calendar tests passed against PostgreSQL. Shared active service replaces disconnected writers. Added optional reservation snapshot columns.
- Implemented staged calendar import and private export. Parser timezone and unsupported-calendar tests passed. Testing feed round trips locally.
- PostgreSQL calendar round trip passed for duplicate events, review, cancellations, explicit checkout and conflict rollback. Local feed server only.
- Four destination pages and static preview generated in a temporary directory. Headless Edge passed location opt-in, simulated arrival, stop and calendar interaction. HTTP smoke passed for guest and host lifecycle.
- Added atomic customer registration on reservation, ticket authorization and SQL log privacy. The follow-up smoke test confirmed non-owner denial and rollback.

## Final verification
- Confirmed absence of callers and removed internal/service/booking.go and internal/handlers/rooms.go. The active service covers creation, revalidation and state changes. Lock test source hash remains 67752d7f68d53538b2b953c2b547692d09fae8c6.
- Channel-versus-direct and channel-versus-manual lock tests passed in both orders. Cancellation before import and rejection against pending holds passed. Existing direct contention test passed again.
- Sync tests covered calendar validation, partial snapshots, stale approval refusal, scoped updates, cancellation, privacy and delayed echo prevention. Fixed a stale row ID in the update test after a reviewed deletion and reimport. Final integration and expected-correction suite passed, including the four historical defects.
- go mod verify, Windows build, Linux amd64 cross-build, gofmt, go vet with integration and expected tags, standard tests, JS syntax and git diff --check passed.
- HTTP smoke booted the real service against temporary PostgreSQL, exercised protected tickets, rollback, pending through cancellation, duplicates, errors, inactive room handling, rate editing and export. Headless Edge used simulated coordinates and checked opt-in, stop, date selection and host pending panel. No real location collected.
- Static preview rendered into a new temporary directory and labels reservations offline. Live deployment needs the Go process. The old deployment stub was replaced with verification and Linux artifact packaging.
- No changes to the existing database, no production credentials used, no dependency additions. Runtime migration and server startup tested only on isolated databases.

## Rollout work
- Follow README.md. Review production schema and backup before launching. Set initial host credentials and session secret. Confirm listing-to-room identities, real feeds, HTTPS, upstream log redaction and the observed poll delay. No real channel URL supplied or invented.
- No live deployment, real channel acceptance, search ranking, field GPS or remote Actions run verified. The initial missing GCC issue was resolved using the CLion MinGW toolchain. Linux CI includes -race.
- Status is in memory. Restarting clears last-success timestamps. Reconciliation blocks the snapshot until missing events are verified. Unsupported calendars and conflicts retain existing inventory and require attention. New pending stays hold dates for a maximum of 24 hours. Sync cannot eliminate channel races.
- The host dashboard uses calendar status instead of the disconnected radar. Nearby tips run on the visitor's device. Static previews and location tips cannot replace live backend services.
