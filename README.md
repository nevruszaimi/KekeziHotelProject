# KekeziHotelProject

The live site is the Go server with PostgreSQL. Run from a directory containing
web/templates and web/static. The static preview cannot authenticate guests,
take reservations, poll feeds or serve private calendars.

## Deployment

1. Use Go 1.27.x and PostgreSQL (tested with 16). Build with
   `go build -mod=readonly -o kekezi ./cmd/server`. Deploy the binary and web/
   together. The Linux CI artifact may need `chmod +x kekezi`.
2. Set environment variables on the **server process** through its secret store.
   The application does not read a .env file. Never put credentials in browser
   JavaScript, static hosting files, Git, analytics, screenshots or issue reports.
   - DATABASE_URL points at the intended PostgreSQL database. Use TLS for remote
     databases and Europe/Tirane as the session time zone. Leaving it unset
     selects the development localhost database.
   - HOST_EMAIL selects the host login. HOST_PASSWORD provisions a new host
     once. Set a strong unique password before first startup. Changing the
     variable does not replace an existing password or promote a customer.
   - SESSION_SECRET should be stable, random and private, at least 32 bytes.
     Without it, sessions expire at restart. Set COOKIE_SECURE=true behind HTTPS.
   - PORT defaults to 8080. Set BIND_ADDRESS=127.0.0.1 behind a local reverse
     proxy. Preserve the public Host header for same-origin form checks.
3. Back up the intended database and inspect the actual schema and data before
   first startup. GORM AutoMigrate runs at startup. This release adds nullable
   guest_name, guest_email, guest_phone and guest_notes on bookings so
   reservation details survive account changes. No backfill, drops or changes
   to existing reservations are required. Existing tickets fall back to account
   details. Startup only seeds missing rooms. Keep access to guest data restricted.
4. Run the binary as a long-lived service behind HTTPS. Start with one instance.
   Protect login endpoints at the proxy and suppress or redact access logs for
   /private/calendar/, /ticket/ and login query strings. Never cache them.
   Use the Go server for search traffic and real guests. Test sign-in,
   room rates, a reservation, host actions and HTTPS routing before launch.

## Room price rollout

New installations seed per-guest rates for each room. Before serving the updated site on an existing database, back it up and review rooms and room_occupancy_rates. Stop booking writers and run `psql -X -v ON_ERROR_STOP=1 -f internal/database/room_rates.sql` against the intended database using your normal secure PostgreSQL connection settings. The SQL runs in one transaction and reports updated slugs. It only changes complete legacy schedules with their original capacity and a recognized base rate. Check skipped rooms manually in the host editor before enabling reservations. Without this step an existing database retains its previous rates.

| Unit | Nightly EUR in guest-count order starting with one guest |
| --- | --- |
| Standard double | 60, 60 |
| Economy twin | 55, 55 |
| Both superior triples and city-view triple | 60, 60, 70 |
| Family suite | 75, 75, 75, 105, 125 |

Startup AutoMigrate adds nullable bookings.nightly_cents and bookings.total_cents. Historical stays have unknown prices and remain untouched. Test on staging first. Future host edits only affect new requests.

GET /api/rooms/{slug}/quote requires check_in, check_out (YYYY-MM-DD) and guests. It returns nightly_cents, nights and total_cents and does not reserve inventory. The website passes expected_total_cents when submitting. A changed price returns HTTP 409 and requires review. Legacy clients omitting the expected amount still receive the server-calculated price. Availability retains its original rate fields for compatibility.

## Host release and database upgrade

Use a backed-up staging copy first. Stop older application writers before upgrading. Compare the target schema and indexes with internal/models/models.go, check for duplicate subscription endpoints and review the following counts with the operator.

```sql
SELECT role, count(*) FROM users GROUP BY role;
SELECT status, count(*) FROM bookings GROUP BY status;
SELECT room_id, count(*) FROM room_images GROUP BY room_id;
SELECT to_regclass('push_subscriptions'), to_regclass('booking_events');
```

Start the new binary once on staging. Startup AutoMigrate adds users.verified_at, bookings.expires_at, rooms.gallery, rooms.beds and rooms.area and creates or updates hotels, verifications, booking_events, push_subscriptions and push_deliveries. These retain display settings and order, single-use proof, decision history and notification retries across restarts. Check the resulting schema, host login, room edits and booking smoke flow before production approval. PostgreSQL DDL can take locks. Keep the backup and binary together. For rollback stop writes, reconcile any new bookings and deliveries and restore a validated snapshot under operator supervision. Old binaries do not understand verifying inventory.

No historical decisions are synthesized. Previous pending rows without expiry stay held until the host decides. Existing customer accounts with null verified_at must request a verification code on sign-in. Configure Brevo or SMTP before switching over. The designated host uses the existing password login. Configure its account separately from customer registration.

## Email and booking holds

### Brevo HTTPS delivery on Render

Set the following environment variables on the Go web service. Keep credentials in the service's secret settings and out of Git, browser code and logs. The application reads its process environment at runtime.

| Variable | Required for Brevo | Purpose |
| --- | --- | --- |
| `BREVO_API_KEY` | Yes | Secret Brevo API key with transactional sending permission |
| `PUBLIC_URL` | Yes | Canonical public HTTPS origin without a path, query or fragment |
| `SMTP_FROM` | Yes | Bare email address authorized as a sender in Brevo |
| `SMTP_FROM_NAME` | Optional | Display name shared by both transports |

With a nonblank key, verification codes, resends and reservation messages use [Brevo's transactional API](https://developers.brevo.com/reference/send-transac-email) over HTTPS at `POST https://api.brevo.com/v3/smtp/email`. The SMTP host, username and password are ignored. Use a sender verified in the same Brevo account. Restart the service after changing its environment. The startup log identifies the selected transport without validating live credentials.

A failed API request never triggers an automatic SMTP send. The API client has a 12-second timeout and refuses redirects. Customers can request another verification code after the existing cooldown. Reservation failures use the existing persistent retry schedule, including HTTP 429 and server errors. A 401 or 403 warrants checking credentials and sending permissions. API acceptance cannot establish inbox delivery. Check the provider's transactional logs for delivery and bounce status.

### Local Gmail or other SMTP delivery

Leave `BREVO_API_KEY` unset or blank in your local shell or GoLand configuration to use SMTP. The SMTP settings below apply only to this mode.

Use the outgoing provider of the **sender**. Yahoo, Outlook, Proton Mail and Vivaldi customer inboxes require no server configuration. Each signup uses its own submitted guest email as the SMTP envelope recipient and To header. Resends use the saved unverified customer address. The sender is never a fallback recipient. HOST_EMAIL selects the administrator login independently. Use different addresses for the host and test customers. The From address will be visible to recipients.

Set these on the Go server process only. The application does not automatically read .env files.

| Variable | Value |
| --- | --- |
| PUBLIC_URL | Canonical HTTPS origin with no path. HTTP loopback allowed for tests. |
| SMTP_ADDR | Server hostname and port. Port 465 uses implicit TLS. Other remote ports require STARTTLS. |
| SMTP_FROM | Bare sender address authorized by your provider |
| SMTP_FROM_NAME | Optional public display name, e.g. Hotel SS KEKEZI |
| SMTP_USER | Sender's SMTP login, usually the full mailbox address |
| SMTP_PASSWORD | Provider-issued SMTP or app password. Supply both credentials together. |

**Windows PowerShell example** for an eligible Gmail sender. Replace the example mailbox with your own. Set the existing DATABASE_URL to your development database and configure HOST_EMAIL, HOST_PASSWORD and SESSION_SECRET as described under Deployment before starting the server. Run these commands in the same PowerShell window. Use a private GoLand run configuration instead if launching from the IDE. Do not save credentials in a shared configuration.

```powershell
$env:BIND_ADDRESS = '127.0.0.1'
$env:PORT = '8080'
$env:COOKIE_SECURE = 'false'
$env:PUBLIC_URL = 'http://127.0.0.1:8080'
$env:SMTP_ADDR = 'smtp.gmail.com:587'
$env:SMTP_FROM = 'your-personal-address@gmail.com'
$env:SMTP_FROM_NAME = 'Hotel SS KEKEZI'
$env:SMTP_USER = $env:SMTP_FROM
$credential = Get-Credential -UserName $env:SMTP_USER -Message 'Enter the sender SMTP app password'
$env:SMTP_PASSWORD = $credential.GetNetworkCredential().Password
try {
    go run ./cmd/server
} finally {
    Remove-Item Env:SMTP_PASSWORD -ErrorAction SilentlyContinue
    Remove-Variable credential
}
```

For Gmail use [Google's SMTP settings](https://developers.google.com/workspace/gmail/imap/imap-smtp) and an [app password](https://support.google.com/accounts/answer/185833) when supported. Google requires 2-Step Verification for app passwords. For another sender use its documented SMTP address, login and authorized From address. Port 465 uses implicit TLS. Other remote ports require STARTTLS. Only a literal loopback test receiver can use plaintext. The client supports SMTP AUTH PLAIN. OAuth-only and LOGIN-only senders need a compatible relay or additional authentication support. No provider-specific setting is needed for receiving email.

To move to a business mailbox, replace SMTP_ADDR, SMTP_USER, SMTP_PASSWORD and SMTP_FROM, adjust SMTP_FROM_NAME if desired and restart. Keep the customer records and host login unchanged.

**Inbox test**

1. Open the exact PUBLIC_URL on the computer running the Go server. Use /login registration or the room reservation dialog and enter one customer address. Sign out between tests. Never enter the sender app password on the website.
2. Check the recipient inbox and spam folder. Confirm the From and To headers. Enter the newest six-digit code in the browser where you registered. If you switched browsers, sign in to restore the pending account.
3. Verify the customer can sign in or see the pending ticket. A second use of the code must fail. Repeat for each recipient provider. Successful submission means the provider accepted the message. Inbox placement and subsequent bounces require checking the real mailboxes.
4. If delivery fails, check the selected provider and sender settings and retry at /verify after one minute. No automatic verification or alternate recipient is used. Resending requires a signed verification cookie.

A local list rejects known temporary email domains and their subdomains on customer signup and resend. It is not an exhaustive list. Limits per peer address per ten minutes are 10 signup attempts, 20 password-based login attempts, 60 reservation attempts, 15 verification attempts and 6 resends. A separate one-minute cooldown applies to each account. Automated tests in smoke.mjs always override the mail settings with an authenticated loopback receiver and never contact real inboxes.

### Registration and inventory

Sign up from the booking dialog or the login page. Existing guests can switch to sign-in. The initial anonymous reservation challenge returns 422 with needs_account_setup for either email state. Incorrect credentials return 401 with requires_password. The old account_exists hint has been removed for privacy. Registration can still be distinguished by attempting a full signup. Apply proxy-level abuse controls. Verified reservations return 201 and the ticket URL. A 202 with verification_url requires email action. Never treat it as confirmation.

Only a keyed, account-specific digest of the six-digit code is stored. A signed HttpOnly cookie identifies the pending account for one hour. Sign in again if the cookie expires. Each account allows six code attempts per ten minutes. Verification consumes the challenge once and rechecks room inventory in the same transaction. A booking signup holds nights for 15 minutes. Resend at /verify rotates the code after a one-minute cooldown without extending inventory. Codes expire in 15 minutes. Mail failures support manual resend. Monitor SMTP failures and avoid logging request bodies. In-memory limits use the immediate peer address over ten minutes. A shared proxy can pool these limits across guests. Test the actual ingress before rollout.

Pending approval holds nights for 24 hours. Availability ignores elapsed holds immediately. A worker marks expired records roughly every 30 seconds. Accepted and confirmed stays hold nights until cancelled. Declined, expired and cancelled records remain in history. Guest check-out is exclusive. Manual blocks include the last blocked night.

## My Reservations

Open the side menu after signing in and choose **My Reservations**. The list and ticket pages listen for changes to the signed-in customer's bookings. The cancel action is available for accepted or confirmed stays through the local check-in date. For a pending request or a stay that has already passed its check-in date, contact the hotel. The server rechecks ownership, status and dates under the existing room and booking locks.

## Host dashboard

Open /host on desktop or use the bottom tabs on mobile. Today shows local arrivals, departures, occupancy of active units, pending work and activity. Stays filters by status, date, guest or unit. Expand a row for contact details, history and actions. Leave the dashboard open. A connection message shows when live updates are active. Changes update the pending popup, counts, activity, stay details and calendar in place. Reconnecting automatically reads the latest state. The server rechecks decisions under a room lock. Calendar selects a room, month and night. Adjust the final blocked night before saving. Remove manual closures from the list. Channel closures follow the synchronization workflow below.

Rooms edits existing units, capacity, active status, per-guest nightly rates, description and amenities. Save room data separately from photo changes. Choose up to eight photographs from the gallery or use the camera when available. Preview and upload, use Cover or the arrows to order photos and Remove to detach. Folder originals can be restored. Browser conversion targets 1920 pixels on the longest side. Server validation accepts JPEG and PNG up to 8 MiB each, 16 megapixels and 20 MiB total request size. Allow this at the proxy. Uploaded bytes are re-encoded and stored in PostgreSQL. Publish only photos suitable for public access. Settings controls the hotel introduction, address, map coordinates, contact links, policies and arrival times. Review the built-in local route if changing the hotel location.

### Live reservations and delivery

The Go server keeps one dedicated PostgreSQL session listening on kekezi_inventory. Use a direct database connection or a session-mode pool. Reserve one additional connection per Go process. Allow streaming on GET /host/events through the reverse proxy, disable response buffering and set its idle timeout above the 20-second heartbeat. Authenticate with the usual host session. The stream contains only invalidations. The browser retrieves the protected host view on connection and changes, updating the reservation sections in place. Background tabs may pause until visible. Use Web Push for background delivery.

Startup AutoMigrate creates the additive reservation_mails table with event_id as primary key, attempts and indexed next_attempt. Back up and review staging before a production rollout. No historical events are queued. Roll back with the previous binary after stopping workers and reviewing pending deliveries. Keep the table for reconciliation. No changes to existing customer or booking records are needed.

A submitted request and each subsequent decision queue a customer email to the verified account and one push per subscribed host device. Unverified holds and their expiry do not send reservation notifications. Configure Brevo or SMTP and PUBLIC_URL. The email links to /my-stay. A transport failure leaves the committed booking intact. Both queues retry with exponential backoff, up to six attempts, and suppress obsolete retries. Check reservation_mails and push_deliveries for attempts >= 6. Investigate delivery before replaying exhausted jobs. A crash after provider acceptance can cause a retry. Reservation retries reuse a stable SMTP Message-ID or Brevo idempotency key. Provider deduplication is time-limited. The service worker remembers the latest event ID for each stay in browser cache. These measures cannot guarantee exactly-once delivery.

## Install and enable notifications

Serve /sw.js at the origin root over HTTPS and serve /static/hotel.webmanifest and both PNG icons from the same origin. Install from a supporting browser's menu or the install button when offered. On iOS or iPadOS 16.4 or later use Share, Add to Home Screen, open the installed app and sign in. In Settings choose Enable notifications, then grant permission. Disable from that device to unsubscribe. Browser and OS settings can suppress delivery. See [WebKit Home Screen push](https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/) and [MDN installation guidance](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Making_PWAs_installable).

### Troubleshooting a missing host alert

1. Check the server startup log for `push worker started` and aggregate device, queued and exhausted counts. A disabled worker prints the configuration issue without credentials. Confirm the same VAPID pair is supplied to all Render instances. A local key file does not configure Render.
2. On the intended device, open Host → Settings. Enable notifications and wait for **Server registration confirmed**. Permission alone does not enroll the device. The server logs a numeric device ID after persistence. Retry registration after a key change, or disable and re-enable on that device.
3. Choose **Send test notification**. This rate-limited test sends only to the current host’s saved device and bypasses booking creation. Look for `event=0` in the server log. A 2xx response means provider acceptance. The open dashboard receives a separate display result from the service worker. Check browser and OS permission settings if that result never arrives.
4. Submit a real request from a separate customer account and complete verification. A staging log with zero devices means no queue recipients were available. Staging happens inside the transaction. A worker claim confirms a committed job. Match numeric event and device IDs to provider status. Check VAPID settings for 401/403. A 404/410 removes that subscription. Retry and obsolete-event logs distinguish transient failures from superseded jobs. A sleeping service cannot process retries until it wakes.
5. Close the installed PWA normally and repeat with the screen locked. Confirm the alert opens the expected protected reservation. Use a separate test environment and avoid sharing raw subscription payloads, endpoint URLs, account details or credentials.

### Key setup

Generate a stable P-256 VAPID pair once in a private directory outside the web root. This optional Node command writes a new local file without printing the keys. Restrict its ACL on Windows. Import its values into the server secret store and keep the private key out of the browser, logs and Git.

```sh
node -e "const k=require('node:crypto').createECDH('prime256v1'); k.generateKeys(); require('node:fs').writeFileSync('.env.vapid',['VAPID_PUBLIC_KEY='+k.getPublicKey().toString('base64url'),'VAPID_PRIVATE_KEY='+k.getPrivateKey().toString('base64url')].join('\n'),{flag:'wx',mode:384})"
```

In GoLand, add the private environment file to the server Run Configuration or inject its two variables into the process environment. Also provide VAPID_SUBJECT as an operator contact email unless HOST_EMAIL is explicitly configured. Use separate keys per environment. Running go run in a separate terminal does not inherit the IDE configuration.

Set VAPID_PUBLIC_KEY, VAPID_PRIVATE_KEY and VAPID_SUBJECT (operator email, defaults to HOST_EMAIL). Restart, then enroll each device. Re-enroll after rotating keys. Missing or mismatched keys disable dispatch. Allow outbound HTTPS to the browser push service. Each committed status event except initial verification queues work for subscribed devices. Delivery is at least once with up to six attempts. Gone endpoints (404 or 410) are removed. Investigate exhausted attempts in the dashboard and push_deliveries before retrying. Notification text omits guest data and links to the protected stay. On each physical device, install over reachable HTTPS, sign in, enable notifications and close the app normally. Submit and verify a new reservation from a separate browser. Check that the alert opens the correct expanded stay, then test cancellation with the phone locked. Repeat with the app in the background. Disable notifications on one device and confirm the other still receives them. A simulated service-worker event cannot validate provider routing or operating-system behavior. Keep checking the dashboard.

Offline navigation shows a connection warning. Only offline assets and icons use service-worker caching. No offline mutation queue exists. After a lost response reconnect and check the persisted state before resubmitting.

## Booking.com calendars

**Initially off.** Leave KEKEZI_CALENDARS and BOOKING_ICS_FEEDS unset.
There is no Booking.com URL in this repository. Check that the actual listing
supports calendar import and export. Each configured room represents one
physical sellable unit. Do not map a pooled listing to one room.

Find room IDs in the target database with
`SELECT id, slug, name, is_active FROM rooms ORDER BY id;`.
Check for old imported rows before enabling sync with
`SELECT room_id, source, count(*) FROM availability_blocks GROUP BY 1,2;`.
Review any legacy booking_com rows manually. They have no reliable listing
namespace and are deliberately left untouched. Resolve conflicts before enabling.

When Booking.com supplies its private calendar URL, set **KEKEZI_CALENDARS**
on the Go server to a JSON array of objects. Each object has these fields.

| Field | Meaning |
| --- | --- |
| RoomID | Numeric rooms.id in this database |
| Listing | Stable unique Booking.com unit identifier, visible only to hosts |
| ICSURL | Actual private HTTPS export URL copied from the matching Booking.com listing |
| Token | Independent random secret per unit for reading the hotel's export |

The following PowerShell example consumes the real values from private environment
variables. Supply them outside the repository. Repeat the object for each unit
with a distinct token. Store the resulting secret persistently before restarting.

```powershell
$mapping = @{
    RoomID = [int]$env:HOTEL_ROOM_ID
    Listing = $env:BOOKING_LISTING_ID
    ICSURL = $env:BOOKING_PRIVATE_ICAL_URL
    Token = $env:HOTEL_PRIVATE_FEED_TOKEN
}
$env:KEKEZI_CALENDARS = ConvertTo-Json -InputObject @($mapping) -Compress
```

Generate the token once using 32 random bytes encoded as hex, for example
`openssl rand -hex 32` in a private shell. Accepted characters are letters,
digits, underscore and hyphen, length 32 to 128. Treat the entire feed path
as a bearer credential. A token alone enables export only. ICSURL alone
enables import only. The legacy BOOKING_ICS_FEEDS variable accepts comma-separated
roomID=URL entries for import only, using the room ID as listing identifier.
Never configure both variables. Changing Listing changes identity scope.

In Booking.com's corresponding unit, import your public HTTPS origin followed
by **/private/calendar/** and the unit's Token. Paste that URL only into
the approved channel. Rotate a leaked token and update the channel immediately.
Exports include active verification holds, pending, accepted and confirmed dates plus manual closures,
with opaque identifiers and no guest details. External blocks are excluded.
Cancellation and decline remove the stay from subsequent snapshots.

### Operations and limits

- Start with one unit. In /host check listing, last successful import since
  restart (UTC) and any problem. Sync now fetches that listing again.
  Imports run at startup and every 15 minutes. Check both calendars against
  a known date range before enabling sales. Last success and errors are
  process-local. Reload the dashboard after a run.
- Direct stays and source DTEND use exclusive checkout. The importer converts
  each range to the inclusive last blocked night stored locally. Timed events
  use hotel calendar days. UTC and named IANA time zones are supported.
  Same-day timed events without a stay, recurrences, conflicting duplicate
  UIDs, malformed data, unsupported components, redirects, partial HTTP
  responses and feeds over 4 MiB are rejected for review.
- UIDs are scoped by room and listing. Explicit STATUS:CANCELLED entries
  release only their matching imported blocks. Missing entries can indicate a
  truncated feed. Verify every missing range directly on Booking.com before
  approving removal in /host. The server refetches and checks the review
  fingerprint. A failed, conflicting or unapproved snapshot rolls back in full,
  including new events. Until corrected, reconcile both channels manually.
- Concurrent local writers lock the room in PostgreSQL. This cannot lock
  Booking.com inventory. iCal polling has delays on both sides. Double bookings
  are still possible. For stronger coordination, use an approved connectivity
  agreement and adapt its events to the same room transaction.

## Visitor information

`/city` lists Gjirokastër guides and neighbourhood notes. `/contact` shows guest FAQs and arrival information. Set Phone and Public email in the host Settings to publish them on the Contact page.

The retained archive image `web/static/images/tepelene.jpg` is by [Aktron](https://commons.wikimedia.org/wiki/File%3ATepelen%C3%AB%2C_cesta_do_m%C4%9Bsta.jpg), [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). It is no longer displayed in the city guide.

## Checks

```text
go mod verify
go build -mod=readonly ./...
go vet -mod=readonly -tags "integration,expected" ./...
go test -mod=readonly -count=1 ./...
go test -mod=readonly -tags "integration,expected" -count=1 ./...
go test -race -mod=readonly -tags "integration,expected" -count=1 ./...
node smoke.mjs
```

Integration and smoke tests require a local Docker engine with postgres:16
already cached. They boot isolated temporary databases. Smoke uses Node 24
without npm dependencies. Set TEST_BROWSER to a Chromium or Edge executable
for browser coverage. The workflow also runs the race detector on Linux.
Generate a static preview with `go run ./cmd/preview` in a clean checkout
or set PREVIEW_OUTPUT to a fresh temporary directory. Vercel is preview-only.
See PROGRESS.md for results. BOOKING_BASELINE.md is historical.
