document.addEventListener("DOMContentLoaded", () => {
    const toggleBtn = document.getElementById("nav-drawer-toggle");
    const closeBtn = document.getElementById("nav-drawer-close");
    const drawer = document.getElementById("nav-drawer");
    const backdrop = document.getElementById("nav-drawer-backdrop");

    const amenitiesModal = document.getElementById("amenities-modal");
    const amenitiesBackdrop = document.getElementById("amenities-modal-backdrop");
    const amenitiesTitle = document.getElementById("amenities-modal-title");
    const amenitiesSections = document.getElementById("amenities-modal-sections");
    const amenitiesClose = document.getElementById("amenities-modal-close");

    function closeAmenitiesModal() {
        if (amenitiesModal) amenitiesModal.hidden = true;
        if (amenitiesBackdrop) amenitiesBackdrop.hidden = true;
    }

    function renderGroupedAmenities(rawAmenities) {
        if (!amenitiesSections) return;
        amenitiesSections.innerHTML = "";

        const groups = new Map();
        String(rawAmenities || "")
            .split("||")
            .map((entry) => entry.trim())
            .filter(Boolean)
            .forEach((entry) => {
                const colonIdx = entry.indexOf(":");
                let groupName = "Other";
                let itemLabel = entry;

                if (colonIdx > 0) {
                    const candidateGroup = entry.slice(0, colonIdx).trim();
                    if (candidateGroup.toLowerCase() === "highlights") return;
                    groupName = candidateGroup || "Other";
                    itemLabel = entry.slice(colonIdx + 1).trim();
                }

                if (!itemLabel) return;

                if (!groups.has(groupName)) {
                    groups.set(groupName, []);
                }
                groups.get(groupName).push(itemLabel);
            });

        groups.forEach((items, groupName) => {
            const section = document.createElement("section");
            section.className = "amenities-group";

            const heading = document.createElement("h3");
            heading.className = "amenities-group-title";
            heading.textContent = groupName;
            section.appendChild(heading);

            const ul = document.createElement("ul");
            ul.className = "amenities-group-list";
            items.forEach((label) => {
                const li = document.createElement("li");
                li.textContent = label;
                ul.appendChild(li);
            });
            section.appendChild(ul);

            amenitiesSections.appendChild(section);
        });
    }

    document.addEventListener("click", (event) => {
        const opener = event.target.closest(".js-open-amenities");
        if (!opener || !amenitiesModal || !amenitiesBackdrop) return;

        event.preventDefault();
        const roomName = opener.dataset.roomName || "Room Amenities";
        if (amenitiesTitle) amenitiesTitle.textContent = roomName;
        renderGroupedAmenities(opener.dataset.amenities || "");

        amenitiesModal.hidden = false;
        amenitiesBackdrop.hidden = false;
    });

    amenitiesClose?.addEventListener("click", closeAmenitiesModal);
    amenitiesBackdrop?.addEventListener("click", closeAmenitiesModal);

    let drawerTimer = null;

    function setDrawerOpen(open) {
        if (!drawer || !backdrop || !toggleBtn) return;
        if (drawerTimer) {
            clearTimeout(drawerTimer);
            drawerTimer = null;
        }
        toggleBtn.setAttribute("aria-expanded", String(open));
        drawer.setAttribute("aria-hidden", String(!open));
        document.body.style.overflow = open ? "hidden" : "";

        if (open) {
            backdrop.hidden = false;
            requestAnimationFrame(() => {
                backdrop.classList.add("is-open");
                drawer.classList.add("is-open");
            });
        } else {
            backdrop.classList.remove("is-open");
            drawer.classList.remove("is-open");
            drawerTimer = setTimeout(() => {
                if (!drawer.classList.contains("is-open")) {
                    backdrop.hidden = true;
                }
            }, 240);
        }
    }

    if (toggleBtn) {
        toggleBtn.addEventListener("click", () => {
            const isOpen = toggleBtn.getAttribute("aria-expanded") === "true";
            setDrawerOpen(!isOpen);
        });
    }

    if (closeBtn) {
        closeBtn.addEventListener("click", () => setDrawerOpen(false));
    }

    if (backdrop) {
        backdrop.addEventListener("click", () => setDrawerOpen(false));
    }

    document.addEventListener("keydown", (event) => {
        if (event.key === "Escape") {
            if (amenitiesModal && !amenitiesModal.hidden) {
                closeAmenitiesModal();
                return;
            }
            setDrawerOpen(false);
        }
    });

    document.addEventListener("click", (event) => {
        if (event.target.closest("a, button, input, select, textarea, .js-open-booking, .js-open-amenities")) return;
        const card = event.target.closest(".js-room-card[data-href]");
        if (card && card.dataset.href) {
            window.location.href = card.dataset.href;
        }
    });

    const stage = document.getElementById("showcase-stage");
    if (stage) {
        const slides = Array.from(stage.querySelectorAll(".showcase-slide"));
        const dots = Array.from(document.querySelectorAll(".showcase-dot"));
        const prevBtn = document.getElementById("showcase-prev");
        const nextBtn = document.getElementById("showcase-next");
        let currentIndex = 0;
        let prevClearTimer = null;

        function goToSlide(index) {
            if (!slides.length) return;
            const targetIndex = ((index % slides.length) + slides.length) % slides.length;
            if (targetIndex === currentIndex) return;

            const previousIndex = currentIndex;
            currentIndex = targetIndex;

            clearTimeout(prevClearTimer);
            slides.forEach((slide, i) => {
                slide.classList.remove("is-prev");
                if (i === previousIndex) {
                    slide.classList.add("is-prev");
                }
                slide.classList.toggle("is-active", i === currentIndex);
            });

            dots.forEach((dot, i) => {
                dot.classList.toggle("active", i === currentIndex);
                dot.setAttribute("aria-pressed", String(i === currentIndex));
            });

            prevClearTimer = setTimeout(() => {
                slides.forEach((slide) => slide.classList.remove("is-prev"));
            }, 960);
        }

        if (prevBtn) {
            prevBtn.addEventListener("click", () => goToSlide(currentIndex - 1));
        }

        if (nextBtn) {
            nextBtn.addEventListener("click", () => goToSlide(currentIndex + 1));
        }

        dots.forEach((dot, i) => {
            dot.setAttribute("aria-pressed", String(i === currentIndex));
            dot.addEventListener("click", () => {
                const target = Number(dot.dataset.target || 0);
                goToSlide(target);
            });
        });

        let touchStartX = 0;
        let touchStartY = 0;

        stage.addEventListener(
            "touchstart",
            (event) => {
                const touch = event.changedTouches[0];
                touchStartX = touch.clientX;
                touchStartY = touch.clientY;
            },
            { passive: true }
        );

        stage.addEventListener(
            "touchend",
            (event) => {
                const touch = event.changedTouches[0];
                const dx = touch.clientX - touchStartX;
                const dy = touch.clientY - touchStartY;
                if (Math.abs(dx) > 45 && Math.abs(dx) > Math.abs(dy)) {
                    if (dx < 0) {
                        goToSlide(currentIndex + 1);
                    } else {
                        goToSlide(currentIndex - 1);
                    }
                }
            },
            { passive: true }
        );
    }

    const directionsBtn = document.getElementById("get-directions-btn");
    const directionPanel = document.getElementById("direction-panel");
    const hotelMapEl = document.getElementById("hotel-map");
    const stepsListEl = document.getElementById("direction-steps-list");
    const mapStatus = document.getElementById("map-status");

    if (hotelMapEl) {
        // The original Maps URL is the single source of the ordered approach points.
        // Maps URLs specify stops, not a road trace. Never interpolate between them.
        const directions = new URL(document.getElementById("external-maps-link").href);
        const stops = directions.searchParams.get("waypoints").split("|");
        const first = new URL(directions);
        first.searchParams.set("destination", stops[3]);
        first.searchParams.set("waypoints", stops.slice(0, 3).join("|"));
        const last = new URL(directions);
        last.searchParams.set("origin", stops[3]);
        last.searchParams.set("waypoints", stops.slice(4).join("|"));
        document.getElementById("approach-first").href = first.href;
        document.getElementById("approach-last").href = last.href;
        document.getElementById("mobile-approach").hidden = false;

        const mapConfig = {
            hotel: {
                coords: [Number(hotelMapEl.dataset.lat), Number(hotelMapEl.dataset.lon)],
                zoom: 15,
            },
            checkpoints: [
                {
                    step: 1,
                    title: "SH4 → Rruga Gjolek Haska",
                    detail: "Exit SH4 at the north end of town onto Rruga Gjolek Haska.",
                    coords: stops[0].split(",").map(Number),
                },
                {
                    step: 2,
                    title: "Upper Western Loop",
                    detail: "Follow the upper road along the west side, skipping the Old Bazaar.",
                    coords: stops[1].split(",").map(Number),
                },
                {
                    step: 3,
                    title: "Rruga Bilal Golemi",
                    detail: "Continue south along Rruga Bilal Golemi toward Hysen Hoxha.",
                    coords: stops[2].split(",").map(Number),
                },
                {
                    step: 4,
                    title: "Hysen Hoxha Street",
                    detail: "Follow Hysen Hoxha Street toward the eastbound turn.",
                    coords: stops[3].split(",").map(Number),
                },
                {
                    step: 5,
                    title: "Final Approach Turn",
                    detail: "Stay on the drivable street heading east toward the hotel.",
                    coords: stops[4].split(",").map(Number),
                },
                {
                    step: 6,
                    title: "Rruga e Zejtarëve Entrance",
                    detail: "Turn onto the final stretch approaching the hotel.",
                    coords: stops[5].split(",").map(Number),
                },
                {
                    step: 7,
                    title: "Hotel entrance",
                    detail: "Arrive at Rruga e Zejtarëve for check-in and parking.",
                    coords: [Number(hotelMapEl.dataset.lat), Number(hotelMapEl.dataset.lon)],
                },
            ],
        };

        const leafletMap = window.L?.map(hotelMapEl, {
            scrollWheelZoom: false, maxZoom: 19
        }).setView(mapConfig.hotel.coords, mapConfig.hotel.zoom);

        function unavailable() {
            mapStatus.hidden = false;
        }
        async function loadStreets() {
            if (!leafletMap || !window.maplibregl || !L.maplibreGL) return unavailable();
            try {
                const response = await fetch("https://tiles.openfreemap.org/styles/bright");
                if (!response.ok) return unavailable();
                const style = await response.json();
                // Keep roads, place names and directional arrows, omit business POIs.
                style.layers = style.layers.filter(layer => layer["source-layer"] !== "poi");
                const base = L.maplibreGL({
                    style,
                    attributionControl: {customAttribution:
                        '<a href="https://openfreemap.org/">OpenFreeMap</a> © <a href="https://openmaptiles.org/">OpenMapTiles</a> © <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'}
                }).addTo(leafletMap);
                const gl = base.getMaplibreMap();
                gl.on("error", unavailable);
                gl.on("idle", () => {
                    if (gl.queryRenderedFeatures().length) mapStatus.hidden = true;
                });
            } catch {
                unavailable();
            }
        }
        loadStreets();

        const hotelPin = window.L?.divIcon({
            className: "kekezi-hotel-pin",
            html: `<div class="pin-badge">H</div>`,
            iconSize: [34, 34],
            iconAnchor: [17, 17],
            popupAnchor: [0, -17],
        });

        const hotelMarker = window.L?.marker(mapConfig.hotel.coords, { icon: hotelPin, zIndexOffset: 1000, title: hotelMapEl.dataset.label })
            .addTo(leafletMap)
            .bindPopup(
                Object.assign(document.createElement("strong"), {textContent:hotelMapEl.dataset.label}), {maxWidth:160}
            )
            .openPopup();

        const stepMarkers = [];
        let isRouteVisible = false;

        function showCheckpoints() {
            renderStepList();
            if (!leafletMap) return;
            leafletMap.closePopup();
            leafletMap.fitBounds(mapConfig.checkpoints.map(cp => cp.coords), {
                paddingTopLeft: [26, 24], paddingBottomRight: [26, 52]
            });
        }

        function renderStepList() {
            if (!stepsListEl) return;
            stepsListEl.innerHTML = "";

            mapConfig.checkpoints.forEach((cp, index) => {
                const isDestination = index === mapConfig.checkpoints.length - 1;
                let marker = hotelMarker;

                if (leafletMap && !isDestination) {
                    const stepPin = L.divIcon({
                        className: "kekezi-step-pin",
                        html: `<span>${cp.step}</span>`,
                        iconSize: [24, 24],
                        iconAnchor: [12, 12],
                        popupAnchor: [0, -12],
                    });

                    marker = L.marker(cp.coords, { icon: stepPin })
                        .addTo(leafletMap)
                        .bindPopup(`<strong>Step ${cp.step}: ${cp.title}</strong><br><span>${cp.detail}</span>`);
                    stepMarkers.push(marker);
                }

                const li = document.createElement("li");
                li.innerHTML = `
                    <button type="button" class="direction-step-btn">
                        <span class="direction-step-num">${cp.step}</span>
                        <span class="direction-step-text">
                            <strong>${cp.title}</strong>
                            <small>${cp.detail}</small>
                        </span>
                    </button>
                `;
                li.querySelector("button").disabled = !leafletMap;
                li.querySelector("button").addEventListener("click", () => {
                    leafletMap.flyTo(cp.coords, 17, { duration: 0.65 });
                    marker.openPopup();
                });
                stepsListEl.appendChild(li);
            });
        }

        function showRoute() {
            hotelMapEl.classList.add("is-route-active");
            hotelMapEl.dataset.mode = "route";
            if (directionPanel) directionPanel.hidden = false;
            if (directionsBtn) directionsBtn.textContent = "Hide Approach Route";
            isRouteVisible = true;
            leafletMap?.invalidateSize();
            showCheckpoints();
            // Expanding the sticky directions card may shift it above the viewport.
            if (hotelMapEl.getBoundingClientRect().top < 75) {
                hotelMapEl.scrollIntoView({block:"center", behavior:"instant"});
            }
        }

        function hideRoute() {
            while (stepMarkers.length) {
                const m = stepMarkers.pop();
                leafletMap.removeLayer(m);
            }
            if (stepsListEl) stepsListEl.innerHTML = "";

            hotelMapEl.classList.remove("is-route-active");
            hotelMapEl.dataset.mode = "pin";
            if (directionPanel) directionPanel.hidden = true;
            if (directionsBtn) directionsBtn.textContent = "Show Approach Route";

            isRouteVisible = false;
            leafletMap?.invalidateSize();
            leafletMap?.setView(mapConfig.hotel.coords, mapConfig.hotel.zoom);
            hotelMarker?.openPopup();
        }

        directionsBtn?.addEventListener("click", () => {
            directionsBtn.setAttribute("aria-expanded", String(!isRouteVisible));
            if (isRouteVisible) {
                hideRoute();
            } else {
                showRoute();
            }
        });
    }

    const header = document.getElementById("site-header");
    const showcase = document.querySelector(".hotel-showcase");
    const logoBtn = document.getElementById("brand-logo-btn");
    let scrollRafId = null;
    let lastProgress = -1;

    function applyShowcaseProgress(rawProgress) {
        if (!showcase) return;
        const progress = Math.max(0, Math.min(1, rawProgress));
        const eased = 1 - Math.pow(1 - progress, 2.2);
        const rounded = Math.round(eased * 1000) / 1000;

        if (rounded === lastProgress) return;
        lastProgress = rounded;

        showcase.style.setProperty("--showcase-progress", String(rounded));

        if (header) {
            const blend = Math.round((1 - rounded) * 1000) / 1000;
            header.style.setProperty("--header-blend", String(blend));
            header.classList.toggle("is-blended", rounded < 0.5);
        }
    }

    function syncScrollShowcase() {
        scrollRafId = null;
        if (!showcase) return;
        const travelDistance = Math.min(720, Math.max(420, window.innerHeight * 0.65));
        applyShowcaseProgress(window.scrollY / travelDistance);
    }

    function onScrollShowcase() {
        if (scrollRafId !== null) return;
        scrollRafId = window.requestAnimationFrame(syncScrollShowcase);
    }

    if (showcase) {
        syncScrollShowcase();
        window.addEventListener("scroll", onScrollShowcase, { passive: true });
        window.addEventListener("resize", onScrollShowcase, { passive: true });
        if (window.location.hash) {
            const hash = window.location.hash;
            const target =
                document.querySelector(hash) ||
                (hash === "#direction-panel" ? document.getElementById("hotel-map")?.closest(".side-panel") : null);

            if (target) {
                if (hash === "#direction-panel" && directionPanel && directionPanel.hidden) {
                    const directionsBtn = document.getElementById("get-directions-btn");
                    directionsBtn?.click();
                }

                setTimeout(() => {
                    target.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth", block: "start" });
                    syncScrollShowcase();
                }, 120);
            }
        }

    }

    if (logoBtn) {
        logoBtn.addEventListener("click", (event) => {
            if (showcase) {
                event.preventDefault();
                window.scrollTo({ top: 0, behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth" });
            }
        });
    }


    (() => {
        const bookedCard = document.getElementById("open-booked-dates-card");
        const pendingCard = document.getElementById("open-pending-bookings-card");
        if (!bookedCard || !pendingCard) return;

        const readBookings = () => Array.from(document.querySelectorAll("#host-bookings-source .js-host-booking-item")).map((el) => ({
            id: Number(el.dataset.id),
            room_id: Number(el.dataset.roomId),
            room_name: el.dataset.roomName || "",
            guest_name: el.dataset.guestName || "",
            ticket_token: el.dataset.ticketToken || "",
            check_in: el.dataset.checkIn || "",
            check_out: el.dataset.checkOut || "",
            guests: Number(el.dataset.guests) || 1,
            status: el.dataset.status || "",
        }));

        const popupBackdrop = document.getElementById("host-popup-backdrop");
        const listModal = document.getElementById("host-list-modal");
        const listBadge = document.getElementById("host-list-badge");
        const listTitle = document.getElementById("host-list-title");
        const listBody = document.getElementById("host-list-body");
        const listClose = document.getElementById("host-list-close");

        const step1Modal = document.getElementById("host-cancel-confirm-1");
        const step1Meta = document.getElementById("cancel-step1-meta");
        const step1Close = document.getElementById("cancel-step1-close");
        const step1Keep = document.getElementById("cancel-step1-keep");
        const step1Next = document.getElementById("cancel-step1-next");

        const step2Modal = document.getElementById("host-cancel-confirm-2");
        const step2Meta = document.getElementById("cancel-step2-meta");
        const step2Close = document.getElementById("cancel-step2-close");
        const step2Back = document.getElementById("cancel-step2-back");
        const finalForm = document.getElementById("host-cancel-final-form");

        const bookedStatuses = new Set(["booked", "accepted", "confirmed"]);
        let bookedBookings, pendingBookings;
        function updateBookings() {
            const bookings = readBookings();
            bookedBookings = bookings.filter(b => bookedStatuses.has(b.status.toLowerCase()));
            pendingBookings = bookings.filter(b => b.status.toLowerCase() === "pending");
            document.getElementById("booked-dates-count-label").textContent =
                `${bookedBookings.length} active booking(s) — click to inspect or cancel.`;
            document.getElementById("pending-bookings-count-label").textContent =
                `${pendingBookings.length} request(s) — click to accept or decline.`;
        }
        let selectedBookingForCancel = null;
        let lastListMode = "booked";
        updateBookings();
        document.addEventListener("inventory-updated", () => {
            updateBookings();
            if (selectedBookingForCancel && !bookedBookings.some(b=>b.id===selectedBookingForCancel.id)) closeHostPopups();
            if (listModal && !listModal.hidden) openBookingsPopup(lastListMode);
        });

        function closeHostPopups() {
            if (listModal) listModal.hidden = true;
            if (step1Modal) step1Modal.hidden = true;
            if (step2Modal) step2Modal.hidden = true;
            if (popupBackdrop) popupBackdrop.hidden = true;
            selectedBookingForCancel = null;
        }

        function escapeText(val) {
            return String(val ?? "")
                .replace(/&/g, "&amp;")
                .replace(/</g, "&lt;")
                .replace(/>/g, "&gt;")
                .replace(/"/g, "&quot;");
        }

        function openBookingsPopup(mode) {
            lastListMode = mode;
            const isBooked = mode === "booked";
            const items = isBooked ? bookedBookings : pendingBookings;

            if (listBadge) listBadge.textContent = isBooked ? "Booked Dates" : "Pending Booking";
            if (listTitle) listTitle.textContent = isBooked ? "Booked Reservations" : "Pending Reservation Requests";

            if (listBody) {
                if (!items.length) {
                    listBody.innerHTML = `<p class="empty-note">No ${isBooked ? "booked" : "pending"} reservations to show.</p>`;
                } else {
                    listBody.innerHTML = items
                        .map((b) => {
                            const roomName = escapeText(b.room_name || `Room #${b.room_id}`);
                            const guestName = escapeText(b.guest_name || "Guest");
                            const checkIn = escapeText(b.check_in);
                            const checkOut = escapeText(b.check_out);
                            const guests = Number(b.guests) || 1;
                            const status = escapeText(b.status || "pending");
                            const token = b.ticket_token ? escapeText(b.ticket_token) : "";
                            const statusClass = `is-${String(b.status || "pending").toLowerCase()}`;
                            const shortToken = token ? `${token.slice(0, 12)}…` : "";

                            const actionsHtml = isBooked
                                ? `<button type="button" class="btn-outline js-request-cancel" data-booking-id="${Number(b.id)}">Cancel Reservation</button>`
                                : `<form method="POST" action="/host/bookings/${Number(b.id)}/decline" class="inline-form">
                                       <button type="submit" class="btn-outline">Decline</button>
                                   </form>
                                   <form method="POST" action="/host/bookings/${Number(b.id)}/accept" class="inline-form">
                                       <button type="submit" class="btn-primary">Accept</button>
                                   </form>`;

                            return `
                                <article class="host-booking-card">
                                    <div class="host-booking-head">
                                        <h3>${roomName}</h3>
                                        <span class="host-status-pill ${statusClass}">${status}</span>
                                    </div>

                                    <div class="host-booking-grid">
                                        <div class="host-booking-cell">
                                            <small>Guest</small>
                                            <strong>${guestName}</strong>
                                        </div>
                                        <div class="host-booking-cell">
                                            <small>Guests</small>
                                            <strong>${guests}</strong>
                                        </div>
                                        <div class="host-booking-cell">
                                            <small>Check-in</small>
                                            <strong>${checkIn}</strong>
                                        </div>
                                        <div class="host-booking-cell">
                                            <small>Check-out</small>
                                            <strong>${checkOut}</strong>
                                        </div>
                                    </div>

                                    <div class="host-booking-foot">
                                        ${token ? `<a href="/ticket/${encodeURIComponent(b.ticket_token)}" target="_blank" rel="noopener noreferrer" class="host-ticket-link" title="${token}">View Ticket (${shortToken})</a>` : `<span></span>`}
                                        <div class="host-booking-actions">
                                            ${actionsHtml}
                                        </div>
                                    </div>
                                </article>
                            `;
                        })
                        .join("");
                }
            }

            if (step1Modal) step1Modal.hidden = true;
            if (step2Modal) step2Modal.hidden = true;
            if (listModal) listModal.hidden = false;
            if (popupBackdrop) popupBackdrop.hidden = false;
        }


        bookedCard.addEventListener("click", () => openBookingsPopup("booked"));
        pendingCard.addEventListener("click", () => openBookingsPopup("pending"));

        listBody?.addEventListener("click", (event) => {
            const btn = event.target.closest(".js-request-cancel");
            if (!btn) return;
            const id = Number(btn.dataset.bookingId);
            const target = bookedBookings.find((item) => Number(item.id) === id);
            if (!target) return;

            selectedBookingForCancel = target;
            const summary = `${target.room_name || `Room #${target.room_id}`} (${target.check_in} to ${target.check_out})`;
            if (step1Meta) {
                step1Meta.textContent = `First confirmation: cancel ${summary}?`;
            }
            if (step2Meta) {
                step2Meta.textContent = `Second & final confirmation: cancel ${summary}? This action will mark the reservation as cancelled.`;
            }
            if (finalForm) {
                finalForm.action = `/host/bookings/${Number(target.id)}/cancel`;
            }

            if (listModal) listModal.hidden = true;
            if (step2Modal) step2Modal.hidden = true;
            if (step1Modal) step1Modal.hidden = false;
        });

        step1Next?.addEventListener("click", () => {
            if (!selectedBookingForCancel) return;
            if (step1Modal) step1Modal.hidden = true;
            if (step2Modal) step2Modal.hidden = false;
        });

        step1Keep?.addEventListener("click", () => openBookingsPopup(lastListMode));
        step2Back?.addEventListener("click", () => {
            if (step2Modal) step2Modal.hidden = true;
            if (step1Modal) step1Modal.hidden = false;
        });

        [listClose, step1Close, step2Close, popupBackdrop].forEach((el) => {
            el?.addEventListener("click", closeHostPopups);
        });

        document.addEventListener("keydown", (event) => {
            if (event.key === "Escape") {
                closeHostPopups();
            }
        });
    })();

    (() => {
        const modal = document.getElementById("booking-modal");
        const backdrop = document.getElementById("booking-modal-backdrop");
        if (!modal || !backdrop) return;

        const closeBtn = document.getElementById("booking-modal-close");
        const cancelBtn = document.getElementById("booking-cancel-btn");
        const form = document.getElementById("booking-form");
        const titleEl = document.getElementById("booking-modal-title");
        const metaEl = document.getElementById("booking-modal-meta");
        const slugInput = document.getElementById("booking-room-slug");
        const idInput = document.getElementById("booking-room-id");
        const checkInInput = document.getElementById("booking-check-in");
        const checkOutInput = document.getElementById("booking-check-out");
        const guestsSelect = document.getElementById("booking-guests");
        const calGrid = document.getElementById("booking-cal-grid");
        const calLabel = document.getElementById("cal-month-label");
        const prevMonthBtn = document.getElementById("cal-prev-month");
        const nextMonthBtn = document.getElementById("cal-next-month");
        const summaryCheckIn = document.getElementById("summary-checkin");
        const summaryCheckOut = document.getElementById("summary-checkout");
        const summaryTotal = document.getElementById("summary-total");
        const feedbackEl = document.getElementById("booking-feedback");
        const submitBtn = document.getElementById("booking-submit-btn");

        const authModal = document.getElementById("auth-verify-modal");
        const authBadge = document.getElementById("auth-verify-badge");
        const authTitle = document.getElementById("auth-verify-title");
        const authSubtitle = document.getElementById("auth-verify-subtitle");
        const authEmailInput = document.getElementById("auth-verify-email");
        const authPass1Label = document.getElementById("auth-pass1-label");
        const authPassInput = document.getElementById("auth-verify-password");
        const authConfirmWrap = document.getElementById("auth-confirm-pass-wrap");
        const authConfirmInput = document.getElementById("auth-verify-confirm-password");
        const authFeedback = document.getElementById("auth-verify-feedback");
        const authCloseBtn = document.getElementById("auth-verify-close");
        const authCancelBtn = document.getElementById("auth-verify-cancel");
        const authSubmitBtn = document.getElementById("auth-verify-submit");

        let currentRoom = {};
        let quote = null;
        let quoteRequest;
        let submitting = false;
        const currency = new Intl.NumberFormat("en-IE", {style:"currency", currency:"EUR"});
        const nightlyLabel = document.getElementById("summary-nightly");
        let unavailable = null;
        const hotelToday = () => new Intl.DateTimeFormat("sv-SE", {timeZone:"Europe/Tirane", year:"numeric", month:"2-digit", day:"2-digit"}).format(new Date());
        let viewYear, viewMonth;
        let selectedStart = null;
        let selectedEnd = null;
        let pendingPayload = null;
        let authMode = null;

        function toISO(dateObj) {
            const y = dateObj.getFullYear();
            const m = String(dateObj.getMonth() + 1).padStart(2, "0");
            const d = String(dateObj.getDate()).padStart(2, "0");
            return `${y}-${m}-${d}`;
        }

        function parseISO(isoStr) {
            const [y, m, d] = isoStr.split("-").map(Number);
            return new Date(y, m - 1, d);
        }

        function hasUnavailableInRange(start, end) {
            return unavailable === null || unavailable.some(range => range.start_date < end &&
                (range.reason === "reserved" ? range.end_date > start : range.end_date >= start));
        }

        function setFeedback(msg, isError = true) {
            if (!feedbackEl) return;
            if (!msg) {
                feedbackEl.hidden = true;
                feedbackEl.textContent = "";
                return;
            }
            feedbackEl.hidden = false;
            feedbackEl.textContent = msg;
            feedbackEl.classList.toggle("is-error", isError);
            feedbackEl.classList.toggle("is-success", !isError);
        }

        function setAuthFeedback(msg) {
            if (!authFeedback) return;
            if (!msg) {
                authFeedback.hidden = true;
                authFeedback.textContent = "";
                return;
            }
            authFeedback.hidden = false;
            authFeedback.textContent = msg;
            authFeedback.classList.add("is-error");
        }

        const switchAuth=document.createElement("button");
        switchAuth.type="button";
        switchAuth.className="btn-outline";
        authSubtitle?.after(switchAuth);
        switchAuth.onclick=()=>openAuthPopup(authMode==="create"?"login":"create",pendingPayload?.guest_email);
        function openAuthPopup(mode, email, message) {
            switchAuth.textContent=mode==="create"?"Already registered? Sign in":"New guest? Create account";
            authMode = mode;
            if (!authModal) return;
            if (authEmailInput) authEmailInput.value = email || "";
            if (authPassInput) authPassInput.value = "";
            if (authConfirmInput) authConfirmInput.value = "";

            if (mode === "create") {
                if (authBadge) authBadge.textContent = "Create Account";
                if (authTitle) authTitle.textContent = "Set a Password Twice";
                if (authSubtitle) {
                    authSubtitle.textContent =
                        message || "Choose a password and verify your email within 15 minutes.";
                }
                if (authPass1Label) authPass1Label.textContent = "Create Password (min. 8 characters)";
                if (authConfirmWrap) authConfirmWrap.hidden = false;
                if (authPassInput) authPassInput.autocomplete = "new-password";
            } else {
                if (authBadge) authBadge.textContent = "Existing Account";
                if (authTitle) authTitle.textContent = "Enter Your Password";
                if (authSubtitle) {
                    authSubtitle.textContent =
                        message || "Use your existing account to book.";
                }
                if (authPass1Label) authPass1Label.textContent = "Account Password";
                if (authConfirmWrap) authConfirmWrap.hidden = true;
                if (authPassInput) authPassInput.autocomplete = "current-password";
            }

            setAuthFeedback("");
            modal.hidden = true;
            authModal.hidden = false;
            backdrop.hidden = false;
            authPassInput?.focus();
        }

        function closeAuthPopup() {
            if (authModal) authModal.hidden = true;
            setAuthFeedback("");
            authMode = null;
            modal.hidden = false;
            backdrop.hidden = false;
        }

        function populateGuests(capacity) {
            if (!guestsSelect) return;
            const cap = Number.isInteger(capacity) && capacity <= 10 ? capacity : 0;
            guestsSelect.replaceChildren(new Option("Choose guests", ""));
            for (let i = 1; i <= cap; i++) {
                const opt = document.createElement("option");
                opt.value = String(i);
                opt.textContent = i === 1 ? "1 Guest" : `${i} Guests`;
                guestsSelect.appendChild(opt);
            }
        }

        guestsSelect?.addEventListener("change", updateSummary);
        async function updateSummary() {
            quoteRequest?.abort();
            quote = null;
            document.getElementById("review-price").textContent = "";
            submitBtn.disabled = true;
            checkInInput.value = selectedStart || "";
            checkOutInput.value = selectedEnd || "";
            summaryCheckIn.textContent = selectedStart || "—";
            summaryCheckOut.textContent = selectedEnd || "—";
            nightlyLabel.textContent = "—";
            summaryTotal.textContent = "Choose dates and guests";
            const guests = Number(guestsSelect.value);
            if (!selectedStart || !selectedEnd || !guests || !unavailable ||
                hasUnavailableInRange(selectedStart, selectedEnd)) return;

            const request = new AbortController();
            quoteRequest = request;
            const params = new URLSearchParams({check_in:selectedStart,check_out:selectedEnd,guests});
            summaryTotal.textContent = "Checking price…";
            try {
                const res = await fetch("/api/rooms/" + encodeURIComponent(currentRoom.slug) + "/quote?" + params,
                    {signal:request.signal, cache:"no-store"});
                const data = await res.json();
                if (request.signal.aborted) return;
                if (!res.ok) {
                    summaryTotal.textContent = data.error || "Price unavailable";
                    return;
                }
                if (![data.nights,data.nightly_cents,data.total_cents].every(n=>Number.isSafeInteger(n)&&n>0)) throw Error();
                quote = data;
                document.getElementById("review-price").textContent = "Stay total · " + currency.format(data.total_cents / 100);
                nightlyLabel.textContent = currency.format(data.nightly_cents / 100);
                summaryTotal.textContent = currency.format(data.total_cents / 100) + " · " + data.nights + (data.nights===1?" night":" nights");
                submitBtn.disabled = submitting;
            } catch {
                if (!request.signal.aborted) summaryTotal.textContent = "Price unavailable. Reselect guests to retry.";
            }
        }

        function renderCalendar() {
            if (!calGrid || !calLabel) return;
            calGrid.innerHTML = "";
            const firstOfMonth = new Date(viewYear, viewMonth, 1);
            calLabel.textContent = firstOfMonth.toLocaleDateString("en-GB", { month: "long", year: "numeric" });

            const startOffset = (firstOfMonth.getDay() + 6) % 7;
            const daysInMonth = new Date(viewYear, viewMonth + 1, 0).getDate();
            const todayISO = hotelToday();

            for (let i = 0; i < startOffset; i++) {
                const spacer = document.createElement("span");
                spacer.className = "cal-day is-empty";
                calGrid.appendChild(spacer);
            }

            for (let day = 1; day <= daysInMonth; day++) {
                const dObj = new Date(viewYear, viewMonth, day);
                const iso = toISO(dObj);
                const btn = document.createElement("button");
                btn.type = "button";
                btn.className = "cal-day";
                btn.textContent = String(day);

                const isPast = iso < todayISO;
                const checkoutOnly = selectedStart && !selectedEnd && iso > selectedStart && !hasUnavailableInRange(selectedStart, iso);
                const tomorrow = toISO(new Date(viewYear, viewMonth, day + 1));
                const isUnavailable = !checkoutOnly && hasUnavailableInRange(iso, tomorrow);

                if (isUnavailable) {
                    btn.classList.add("is-unavailable");
                    btn.disabled = true;
                    btn.title = "Unavailable";
                } else if (isPast) {
                    btn.classList.add("is-past");
                    btn.disabled = true;
                }

                if (selectedStart === iso || selectedEnd === iso) {
                    btn.classList.add("is-selected");
                } else if (selectedStart && selectedEnd && iso > selectedStart && iso < selectedEnd) {
                    btn.classList.add("is-in-range");
                }

                btn.addEventListener("click", () => {
                    setFeedback("");
                    if (!selectedStart || (selectedStart && selectedEnd)) {
                        selectedStart = iso;
                        selectedEnd = null;
                    } else if (iso <= selectedStart) {
                        selectedStart = iso;
                        selectedEnd = null;
                    } else {
                        if (hasUnavailableInRange(selectedStart, iso)) {
                            setFeedback("Selected range includes unavailable dates. Pick a clear range.");
                            selectedStart = iso;
                            selectedEnd = null;
                        } else {
                            selectedEnd = iso;
                        }
                    }
                    updateSummary();
                    renderCalendar();
                });

                calGrid.appendChild(btn);
            }
        }

        async function openBookingModal(triggerEl) {
            currentRoom = {
                id: triggerEl.dataset.roomId || "",
                slug: triggerEl.dataset.roomSlug || "",
                name: triggerEl.dataset.roomName || "Room",
                capacity: parseInt(triggerEl.dataset.roomCapacity || "1", 10) || 1,
            };

            if (idInput) idInput.value = currentRoom.id;
            if (slugInput) slugInput.value = currentRoom.slug;
            if (titleEl) titleEl.textContent = `Book ${currentRoom.name}`;
            if (metaEl) {
                metaEl.textContent = "Up to " + currentRoom.capacity + " guests · Choose dates and guests for your price.";
            }
            populateGuests(currentRoom.capacity);

            const now = parseISO(hotelToday());
            viewYear = now.getFullYear();
            viewMonth = now.getMonth();
            selectedStart = null;
            selectedEnd = null;
            unavailable = null;
            const requested = currentRoom;
            updateSummary();
            setFeedback("");
            renderCalendar();

            if (authModal) authModal.hidden = true;
            modal.hidden = false;
            backdrop.hidden = false;

            if (currentRoom.slug) {
                try {
                    const res = await fetch(`/api/rooms/${encodeURIComponent(currentRoom.slug)}/availability`);
                    if (!res.ok) throw new Error();
                    const data = await res.json();
                    if (requested !== currentRoom) return;
                    if (!Array.isArray(data.unavailable)) throw new Error();
                    currentRoom.capacity = data.capacity;
                    populateGuests(currentRoom.capacity);
                    unavailable = data.unavailable;
                    updateSummary();
                    renderCalendar();
                } catch (_) {
                    if (requested === currentRoom) setFeedback("Live availability is unavailable. Reopen the calendar to retry.");
                }
            }
        }

        function closeBookingModal() {
            quoteRequest?.abort();
            quote = null;
            modal.hidden = true;
            if (authModal) authModal.hidden = true;
            backdrop.hidden = true;
            pendingPayload = null;
            authMode = null;
        }

        async function submitReservation(payload) {
            if (submitting) return;
            submitting = true;
            if (submitBtn) submitBtn.disabled = true;
            if (authSubmitBtn) authSubmitBtn.disabled = true;
            try {
                const res = await fetch("/api/reservations", {
                    method: "POST",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify(payload),
                });
                const data = await res.json();

                if (!res.ok) {
                    if (data.price_changed) {
                        closeAuthPopup();
                        pendingPayload = null;
                        setFeedback(data.error);
                        await updateSummary();
                        summaryTotal.scrollIntoView({block:"center",behavior:"instant"});
                        return;
                    }
                    if (data.requires_password) {
                        openAuthPopup("login", payload.guest_email, data.error);
                        return;
                    }
                    if (data.needs_account_setup) {
                        openAuthPopup("create", payload.guest_email, data.error);
                        return;
                    }

                    if (authModal && !authModal.hidden) {
                        setAuthFeedback(data.error || "Could not verify account.");
                    } else {
                        setFeedback(data.error || "Could not create reservation.");
                    }
                    return;
                }

                if (data.verification_url) {window.location.assign(data.verification_url);return;}
                if (data.ticket_url) {
                    window.location.href = data.ticket_url;
                    return;
                }
                setFeedback(`Reservation submitted. Ticket: ${data.ticket_token}`, false);
            } catch (_) {
                const report=authModal && !authModal.hidden ? setAuthFeedback : setFeedback;
                report("Unable to confirm. Reconnect and check your email or stays before retrying.");
            } finally {
                submitting = false;
                if (submitBtn) submitBtn.disabled = !quote;
                if (authSubmitBtn) authSubmitBtn.disabled = false;
            }
        }

        document.addEventListener("click", (e) => {
            const opener = e.target.closest(".js-open-booking");
            if (opener) {
                e.preventDefault();
                openBookingModal(opener);
            }
        });

        closeBtn?.addEventListener("click", closeBookingModal);
        cancelBtn?.addEventListener("click", closeBookingModal);
        backdrop.addEventListener("click", closeBookingModal);

        authCloseBtn?.addEventListener("click", closeAuthPopup);
        authCancelBtn?.addEventListener("click", closeAuthPopup);

        authSubmitBtn?.addEventListener("click", async () => {
            if (!pendingPayload || !authMode) return;
            const pass = authPassInput?.value || "";
            if (!pass) {
                setAuthFeedback("Please enter your password.");
                return;
            }

            if (authMode === "create") {
                const confirmPass = authConfirmInput?.value || "";
                if (pass.length < 8) {
                    setAuthFeedback("Password must be at least 8 characters.");
                    return;
                }
                if (pass !== confirmPass) {
                    setAuthFeedback("Passwords do not match. Please enter the same password twice.");
                    return;
                }
                await submitReservation({
                    ...pendingPayload,
                    password: pass,
                    confirm_password: confirmPass,
                });
                return;
            }

            await submitReservation({
                ...pendingPayload,
                password: pass,
            });
        });

        prevMonthBtn?.addEventListener("click", () => {
            viewMonth--;
            if (viewMonth < 0) {
                viewMonth = 11;
                viewYear--;
            }
            renderCalendar();
        });

        nextMonthBtn?.addEventListener("click", () => {
            viewMonth++;
            if (viewMonth > 11) {
                viewMonth = 0;
                viewYear++;
            }
            renderCalendar();
        });

        form?.addEventListener("submit", async (e) => {
            e.preventDefault();
            setFeedback("");

            if (!selectedStart || !selectedEnd || hasUnavailableInRange(selectedStart, selectedEnd)) {
                setFeedback("Please select both a check-in and check-out date on the calendar.");
                return;
            }

            if (!quote || submitting) return;
            const isLoggedIn = form.dataset.loggedIn === "true";
            const payload = {
                slug: slugInput ? slugInput.value : "",
                check_in: selectedStart,
                check_out: selectedEnd,
                guests: Number(guestsSelect.value),
                expected_total_cents: quote.total_cents,
                notes: document.getElementById("booking-notes")?.value.trim() || "",
            };

            if (!isLoggedIn) {
                const guestName = document.getElementById("booking-guest-name")?.value.trim() || "";
                const guestEmail = document.getElementById("booking-guest-email")?.value.trim() || "";
                const guestPhone = document.getElementById("booking-guest-phone")?.value.trim() || "";

                if (!guestName || !guestEmail || !guestPhone) {
                    setFeedback("Please enter your name, email, and phone number.");
                    return;
                }

                payload.guest_name = guestName;
                payload.guest_email = guestEmail;
                payload.guest_phone = guestPhone;
            }

            pendingPayload = payload;
            await submitReservation(payload);
        });
    })();
});
