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

    function setDrawerOpen(open) {
        if (!drawer || !backdrop || !toggleBtn) return;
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
            setTimeout(() => {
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
        if (card) {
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
        let prevClearTimer;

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

        dots.forEach((dot) => {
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
    const externalMapsLink = document.getElementById("external-maps-link");

    if (hotelMapEl && typeof L !== "undefined") {
        const mapConfig = {
            hotel: {
                name: "Hotel SS KEKEZI",
                subtitle: "Obelisku, Rruga e Zejtarëve · Check-in 12:30 – 21:30",
                coords: [40.07417, 20.13806],
                zoom: 17,
            },
            customWaypoints: [
                [40.08165, 20.14195],
                [40.07874, 20.13576],
                [40.07625, 20.13655],
                [40.07417, 20.13806],
            ],
            checkpoints: [
                {
                    step: 1,
                    title: "Upper Town Bypass Turnoff",
                    detail: "Follow the upper town road instead of turning into the Old Bazaar.",
                    coords: [40.08165, 20.14195],
                },
                {
                    step: 2,
                    title: "Rruga e Zejtarëve Upper Approach",
                    detail: "Continue along the wider drivable hillside road toward Obelisku.",
                    coords: [40.07874, 20.13576],
                },
                {
                    step: 3,
                    title: "Obelisku Access",
                    detail: "Keep right on the drivable stone street leading to the hotel.",
                    coords: [40.07625, 20.13655],
                },
                {
                    step: 4,
                    title: "Hotel SS KEKEZI",
                    detail: "Arrive at Obelisku, Rruga e Zejtarëve for check-in and parking.",
                    coords: [40.07417, 20.13806],
                },
            ],
        };

        const leafletMap = L.map("hotel-map", {
            scrollWheelZoom: false,
        }).setView(mapConfig.hotel.coords, mapConfig.hotel.zoom);

        L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {
            attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors',
            maxZoom: 19,
        }).addTo(leafletMap);

        const hotelPin = L.divIcon({
            className: "kekezi-hotel-pin",
            html: `<div class="pin-badge">H</div>`,
            iconSize: [34, 34],
            iconAnchor: [17, 17],
            popupAnchor: [0, -17],
        });

        const hotelMarker = L.marker(mapConfig.hotel.coords, { icon: hotelPin })
            .addTo(leafletMap)
            .bindPopup(
                `<strong>${mapConfig.hotel.name}</strong><br><span>${mapConfig.hotel.subtitle}</span>`
            )
            .openPopup();

        let routeHalo = null;
        let routeLine = null;
        let userHalo = null;
        let userLine = null;
        let userMarker = null;
        let cachedRoadLatLngs = null;
        let geoWatchId = null;
        let lastRouteKey = "";
        const stepMarkers = [];
        let isRouteVisible = false;

        let statusEl = document.getElementById("gps-route-status");
        if (!statusEl && directionPanel) {
            statusEl = document.createElement("p");
            statusEl.id = "gps-route-status";
            statusEl.className = "direction-copy";
            directionPanel.insertBefore(statusEl, stepsListEl || externalMapsLink || null);
        }

        function setGpsStatus(text) {
            if (statusEl) {
                statusEl.textContent = text;
            }
        }

        function updateExternalLink(userCoords = null) {
            if (!externalMapsLink) return;
            const [hLat, hLng] = mapConfig.hotel.coords;
            if (userCoords) {
                const [uLat, uLng] = userCoords;
                const viaPoints = mapConfig.customWaypoints
                    .slice(0, -1)
                    .map(([wLat, wLng]) => `${wLat},${wLng}`)
                    .join("|");
                externalMapsLink.href = `https://www.google.com/maps/dir/?api=1&origin=${uLat},${uLng}&destination=${hLat},${hLng}&waypoints=${encodeURIComponent(viaPoints)}&travelmode=driving`;
            } else {
                const viaPoints = mapConfig.customWaypoints
                    .slice(1, -1)
                    .map(([wLat, wLng]) => `${wLat},${wLng}`)
                    .join("|");
                externalMapsLink.href = `https://www.google.com/maps/dir/?api=1&destination=${hLat},${hLng}&waypoints=${encodeURIComponent(viaPoints)}&travelmode=driving`;
            }
        }

        updateExternalLink();

        function calculateDistance(a, b) {
            const R = 6371000;
            const lat1 = (a[0] * Math.PI) / 180;
            const lat2 = (b[0] * Math.PI) / 180;
            const dLat = ((b[0] - a[0]) * Math.PI) / 180;
            const dLng = ((b[1] - a[1]) * Math.PI) / 180;
            const h =
                Math.sin(dLat / 2) * Math.sin(dLat / 2) +
                Math.cos(lat1) * Math.cos(lat2) * Math.sin(dLng / 2) * Math.sin(dLng / 2);
            return R * (2 * Math.atan2(Math.sqrt(h), Math.sqrt(1 - h)));
        }

        function formatDistance(meters) {
            if (!Number.isFinite(meters) || meters <= 0) return "";
            if (meters < 1000) {
                return `${Math.round(meters)} m`;
            }
            return `${(meters / 1000).toFixed(1)} km`;
        }

        function findNearestWaypoint(userCoords) {
            let nearestIndex = 0;
            let nearestDistance = Infinity;
            mapConfig.customWaypoints.forEach((point, index) => {
                const d = calculateDistance(userCoords, point);
                if (d < nearestDistance) {
                    nearestDistance = d;
                    nearestIndex = index;
                }
            });
            return nearestIndex;
        }

        async function resolveCustomRouteGeometry() {
            if (cachedRoadLatLngs) return cachedRoadLatLngs;
            try {
                const coordParam = mapConfig.customWaypoints
                    .map(([lat, lng]) => `${lng},${lat}`)
                    .join(";");
                const res = await fetch(
                    `https://router.project-osrm.org/route/v1/driving/${coordParam}?overview=full&geometries=geojson`
                );
                if (res.ok) {
                    const data = await res.json();
                    const coords = data?.routes?.[0]?.geometry?.coordinates;
                    if (Array.isArray(coords) && coords.length > 1) {
                        cachedRoadLatLngs = coords.map(([lng, lat]) => [lat, lng]);
                        return cachedRoadLatLngs;
                    }
                }
            } catch (_) {}
            cachedRoadLatLngs = mapConfig.customWaypoints;
            return cachedRoadLatLngs;
        }

        function renderStepList() {
            if (!stepsListEl) return;
            stepsListEl.innerHTML = "";

            mapConfig.checkpoints.forEach((cp, index) => {
                const isDestination = index === mapConfig.checkpoints.length - 1;
                let marker = hotelMarker;

                if (!isDestination) {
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
                li.querySelector("button").addEventListener("click", () => {
                    leafletMap.flyTo(cp.coords, 17, { duration: 0.65 });
                    marker.openPopup();
                });
                stepsListEl.appendChild(li);
            });
        }

        async function drawCustomRoute() {
            const latLngs = await resolveCustomRouteGeometry();
            if (!isRouteVisible) return;

            if (!routeHalo) {
                routeHalo = L.polyline(latLngs, {
                    color: "#FCFBF8",
                    weight: 7,
                    opacity: 0.92,
                    lineCap: "round",
                    lineJoin: "round",
                }).addTo(leafletMap);
            }
            if (!routeLine) {
                routeLine = L.polyline(latLngs, {
                    color: "#3A2C22",
                    weight: 4,
                    opacity: 0.95,
                    dashArray: "8, 7",
                    lineCap: "round",
                    lineJoin: "round",
                }).addTo(leafletMap);
            }
            if (stepsListEl && !stepsListEl.children.length) {
                renderStepList();
            }
        }

        async function buildGuestRoute(userLat, userLng) {
            const waypointIndex = findNearestWaypoint([userLat, userLng]);
            const routePoints = [
                [userLat, userLng],
                ...mapConfig.customWaypoints.slice(waypointIndex),
            ];

            try {
                const coordString = routePoints
                    .map(([lat, lng]) => `${lng},${lat}`)
                    .join(";");
                const res = await fetch(
                    `https://router.project-osrm.org/route/v1/driving/${coordString}?overview=full&geometries=geojson`
                );
                if (res.ok) {
                    const data = await res.json();
                    const coords = data?.routes?.[0]?.geometry?.coordinates;
                    if (Array.isArray(coords) && coords.length > 1) {
                        return {
                            latLngs: coords.map(([lng, lat]) => [lat, lng]),
                            distanceMeters: Number(data?.routes?.[0]?.distance) || 0,
                            durationSec: Number(data?.routes?.[0]?.duration) || 0,
                        };
                    }
                }
            } catch (_) {}

            return {
                latLngs: routePoints,
                distanceMeters: calculateDistance([userLat, userLng], mapConfig.hotel.coords),
                durationSec: 0,
            };
        }

        function setUserPolyline(latLngs) {
            if (!userHalo) {
                userHalo = L.polyline(latLngs, {
                    color: "#FCFBF8",
                    weight: 8,
                    opacity: 0.9,
                    lineCap: "round",
                    lineJoin: "round",
                }).addTo(leafletMap);
            } else {
                userHalo.setLatLngs(latLngs);
            }

            if (!userLine) {
                userLine = L.polyline(latLngs, {
                    color: "#2563EB",
                    weight: 4.5,
                    opacity: 0.95,
                    lineCap: "round",
                    lineJoin: "round",
                }).addTo(leafletMap);
            } else {
                userLine.setLatLngs(latLngs);
            }
        }

        async function applyUserGps(coords, shouldFitBounds = false) {
            if (!isRouteVisible) return;
            const [lat, lng] = coords;
            updateExternalLink([lat, lng]);

            if (!userMarker) {
                userMarker = L.circleMarker([lat, lng], {
                    radius: 8,
                    color: "#FCFBF8",
                    weight: 2.5,
                    fillColor: "#2563EB",
                    fillOpacity: 1,
                })
                    .addTo(leafletMap)
                    .bindPopup("<strong>Your Live GPS Location</strong>");
            } else {
                userMarker.setLatLng([lat, lng]);
            }

            const routeKey = `${lat.toFixed(4)},${lng.toFixed(4)}`;
            if (routeKey !== lastRouteKey) {
                lastRouteKey = routeKey;
                const built = await buildGuestRoute(lat, lng);
                if (!isRouteVisible) return;
                setUserPolyline(built.latLngs);

                const distLabel = formatDistance(
                    built.distanceMeters || calculateDistance([lat, lng], mapConfig.hotel.coords)
                );
                const mins = built.durationSec ? Math.max(1, Math.round(built.durationSec / 60)) : 0;
                if (mins > 0 && distLabel) {
                    setGpsStatus(`Live GPS active · ${distLabel} (~${mins} min drive) via recommended approach.`);
                } else if (distLabel) {
                    setGpsStatus(`Live GPS active · ${distLabel} to Hotel SS KEKEZI via recommended approach.`);
                } else {
                    setGpsStatus("Live GPS active · Following recommended approach to Hotel SS KEKEZI.");
                }
            }

            if (shouldFitBounds && userLine && userLine.getBounds().isValid()) {
                leafletMap.fitBounds(userLine.getBounds(), { padding: [30, 30] });
            }
        }

        function stopGpsWatch() {
            if (geoWatchId !== null && navigator.geolocation) {
                navigator.geolocation.clearWatch(geoWatchId);
                geoWatchId = null;
            }
            lastRouteKey = "";
        }

        async function showRoute() {
            hotelMapEl.classList.add("is-route-active");
            hotelMapEl.dataset.mode = "route";
            if (directionPanel) directionPanel.hidden = false;
            if (directionsBtn) directionsBtn.textContent = "Hide Approach Route";
            isRouteVisible = true;
            leafletMap.invalidateSize();

            await drawCustomRoute();

            if (!navigator.geolocation) {
                setGpsStatus("GPS is not supported on this browser. Showing recommended approach route.");
                if (routeLine && routeLine.getBounds().isValid()) {
                    leafletMap.fitBounds(routeLine.getBounds(), { padding: [26, 26] });
                }
                return;
            }

            setGpsStatus("Requesting GPS location permission...");
            let hasCenteredOnce = false;

            stopGpsWatch();
            geoWatchId = navigator.geolocation.watchPosition(
                async (pos) => {
                    const centerNow = !hasCenteredOnce;
                    hasCenteredOnce = true;
                    await applyUserGps([pos.coords.latitude, pos.coords.longitude], centerNow);
                },
                (err) => {
                    if (err && err.code === 1) {
                        setGpsStatus("Location permission denied. Showing recommended approach route to the hotel.");
                    } else {
                        setGpsStatus("Unable to read live GPS right now. Showing recommended approach route.");
                    }
                    if (routeLine && routeLine.getBounds().isValid()) {
                        leafletMap.fitBounds(routeLine.getBounds(), { padding: [26, 26] });
                    }
                },
                { enableHighAccuracy: true, timeout: 10000, maximumAge: 5000 }
            );
        }

        function hideRoute() {
            stopGpsWatch();
            if (routeHalo) {
                leafletMap.removeLayer(routeHalo);
                routeHalo = null;
            }
            if (routeLine) {
                leafletMap.removeLayer(routeLine);
                routeLine = null;
            }
            if (userHalo) {
                leafletMap.removeLayer(userHalo);
                userHalo = null;
            }
            if (userLine) {
                leafletMap.removeLayer(userLine);
                userLine = null;
            }
            if (userMarker) {
                leafletMap.removeLayer(userMarker);
                userMarker = null;
            }
            while (stepMarkers.length) {
                const m = stepMarkers.pop();
                leafletMap.removeLayer(m);
            }
            if (stepsListEl) stepsListEl.innerHTML = "";

            updateExternalLink();
            hotelMapEl.classList.remove("is-route-active");
            hotelMapEl.dataset.mode = "pin";
            if (directionPanel) directionPanel.hidden = true;
            if (directionsBtn) directionsBtn.textContent = "Get Direction to the Hotel";

            isRouteVisible = false;
            leafletMap.invalidateSize();
            leafletMap.setView(mapConfig.hotel.coords, mapConfig.hotel.zoom);
        }

        directionsBtn?.addEventListener("click", () => {
            if (isRouteVisible) {
                hideRoute();
            } else {
                showRoute();
            }
        });

        window.addEventListener("beforeunload", stopGpsWatch);
    }

    const header = document.getElementById("site-header");
    const showcase = document.querySelector(".hotel-showcase");
    const logoBtn = document.getElementById("brand-logo-btn");

    function syncScrollShowcase() {
        if (!showcase) return;
        const isCollapsed = window.scrollY > 60;
        showcase.classList.toggle("is-compact", isCollapsed);
        if (header) {
            header.classList.toggle("is-blended", !isCollapsed);
        }
    }

    if (showcase) {
        syncScrollShowcase();
        window.addEventListener("scroll", syncScrollShowcase, { passive: true });
    }

    if (logoBtn) {
        logoBtn.addEventListener("click", (event) => {
            if (showcase) {
                event.preventDefault();
                window.scrollTo({ top: 0, behavior: "smooth" });
                showcase.classList.remove("is-compact");
                if (header) {
                    header.classList.add("is-blended");
                }
            }
        });
    }

    (() => {
        const bookedCard = document.getElementById("open-booked-dates-card");
        const pendingCard = document.getElementById("open-pending-bookings-card");
        if (!bookedCard || !pendingCard) return;

        const bookings = Array.from(document.querySelectorAll("#host-bookings-source .js-host-booking-item")).map((el) => ({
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
        const bookedBookings = bookings.filter((b) => bookedStatuses.has(String(b.status || "").toLowerCase()));
        const pendingBookings = bookings.filter((b) => String(b.status || "").toLowerCase() === "pending");

        const bookedCountEl = document.getElementById("booked-dates-count-label");
        const pendingCountEl = document.getElementById("pending-bookings-count-label");
        if (bookedCountEl) {
            bookedCountEl.textContent = `${bookedBookings.length} active booking(s) — click to inspect or cancel.`;
        }
        if (pendingCountEl) {
            pendingCountEl.textContent = `${pendingBookings.length} request(s) — click to accept or decline.`;
        }

        let selectedBookingForCancel = null;
        let lastListMode = "booked";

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
                        const status = escapeText(b.status);
                        const token = b.ticket_token ? escapeText(b.ticket_token) : "";

                        const actionsHtml = isBooked
                            ? `<div class="booking-modal-actions">
                                   <button type="button" class="btn-outline js-request-cancel" data-booking-id="${Number(b.id)}">Cancel Reservation</button>
                               </div>`
                            : `<div class="booking-modal-actions">
                                   <form method="POST" action="/host/bookings/${Number(b.id)}/accept" class="inline-form">
                                       <button type="submit" class="btn-primary">Accept</button>
                                   </form>
                                   <form method="POST" action="/host/bookings/${Number(b.id)}/decline" class="inline-form">
                                       <button type="submit" class="btn-outline">Decline</button>
                                   </form>
                               </div>`;

                        return `
                            <article class="panel room-card">
                                <div class="room-header">
                                    <h3>${roomName}</h3>
                                    <span class="room-rate">${status}</span>
                                </div>
                                <div class="room-meta">
                                    <span>Guest: <strong>${guestName}</strong></span>
                                    <span>Check-in: <strong>${checkIn}</strong></span>
                                    <span>Check-out: <strong>${checkOut}</strong></span>
                                    <span>Guests: <strong>${guests}</strong></span>
                                    ${token ? `<span>Token: <a href="/ticket/${encodeURIComponent(b.ticket_token)}">${token}</a></span>` : ""}
                                </div>
                                ${actionsHtml}
                            </article>
                        `;
                    })
                    .join("");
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

        let currentRoom = { id: "", slug: "", name: "", capacity: 1, rate: 0 };
        let unavailableSet = new Set();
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

        function expandRangesToSet(ranges) {
            const set = new Set();
            for (const r of ranges || []) {
                if (!r.start_date || !r.end_date) continue;
                const cur = parseISO(r.start_date);
                const end = parseISO(r.end_date);
                const stop = r.reason === "reserved" ? end : new Date(end.getFullYear(), end.getMonth(), end.getDate() + 1);
                let guard = 0;
                while (cur < stop && guard < 730) {
                    set.add(toISO(cur));
                    cur.setDate(cur.getDate() + 1);
                    guard++;
                }
            }
            return set;
        }

        function hasUnavailableInRange(startISO, endISO) {
            const cur = parseISO(startISO);
            const end = parseISO(endISO);
            while (cur < end) {
                if (unavailableSet.has(toISO(cur))) return true;
                cur.setDate(cur.getDate() + 1);
            }
            return false;
        }

        function setFeedback(msg, isError = true) {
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

        function openAuthPopup(mode, email, message) {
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
                        message || "No account found with this email. Enter a password twice to create your account and book.";
                }
                if (authPass1Label) authPass1Label.textContent = "Create Password (min. 8 characters)";
                if (authConfirmWrap) authConfirmWrap.hidden = false;
                if (authPassInput) authPassInput.autocomplete = "new-password";
            } else {
                if (authBadge) authBadge.textContent = "Existing Account";
                if (authTitle) authTitle.textContent = "Enter Your Password";
                if (authSubtitle) {
                    authSubtitle.textContent =
                        message || "This email is already registered. Enter your password to prove your identity and book.";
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
            const cap = Math.max(1, parseInt(capacity, 10) || 1);
            guestsSelect.innerHTML = "";
            for (let i = 1; i <= cap; i++) {
                const opt = document.createElement("option");
                opt.value = String(i);
                opt.textContent = i === 1 ? "1 Guest" : `${i} Guests`;
                guestsSelect.appendChild(opt);
            }
        }

        function updateSummary() {
            checkInInput.value = selectedStart || "";
            checkOutInput.value = selectedEnd || "";
            summaryCheckIn.textContent = selectedStart || "—";
            summaryCheckOut.textContent = selectedEnd || "—";

            if (selectedStart && selectedEnd) {
                const nights = Math.round((parseISO(selectedEnd) - parseISO(selectedStart)) / 86400000);
                const total = nights > 0 ? nights * currentRoom.rate : 0;
                summaryTotal.textContent = `€${total.toFixed(2)} (${nights} ${nights === 1 ? "night" : "nights"})`;
            } else {
                summaryTotal.textContent = `€0.00`;
            }
        }

        function renderCalendar() {
            calGrid.innerHTML = "";
            const firstOfMonth = new Date(viewYear, viewMonth, 1);
            calLabel.textContent = firstOfMonth.toLocaleDateString("en-GB", { month: "long", year: "numeric" });

            const startOffset = (firstOfMonth.getDay() + 6) % 7;
            const daysInMonth = new Date(viewYear, viewMonth + 1, 0).getDate();
            const todayISO = toISO(new Date());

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
                const isUnavailable = unavailableSet.has(iso);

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

        function parseRate(value) {
            if (typeof value === "number") return Number.isFinite(value) ? value : 0;
            if (value == null) return 0;
            const normalized = String(value).trim().replace(",", ".").replace(/[^0-9.]/g, "");
            const parsed = parseFloat(normalized);
            return Number.isFinite(parsed) ? parsed : 0;
        }

        async function openBookingModal(triggerEl) {
            currentRoom = {
                id: triggerEl.dataset.roomId || "",
                slug: triggerEl.dataset.roomSlug || "",
                name: triggerEl.dataset.roomName || "Room",
                capacity: parseInt(triggerEl.dataset.roomCapacity || "1", 10) || 1,
                rate: parseRate(triggerEl.dataset.roomRate),
            };

            idInput.value = currentRoom.id;
            slugInput.value = currentRoom.slug;
            titleEl.textContent = `Book ${currentRoom.name}`;
            metaEl.textContent = `Up to ${currentRoom.capacity} ${currentRoom.capacity === 1 ? "guest" : "guests"}${currentRoom.rate ? ` · €${currentRoom.rate.toFixed(2)} / night` : ""}`;
            populateGuests(currentRoom.capacity);

            const now = new Date();
            viewYear = now.getFullYear();
            viewMonth = now.getMonth();
            selectedStart = null;
            selectedEnd = null;
            unavailableSet = new Set();
            updateSummary();
            setFeedback("");
            renderCalendar();

            if (authModal) authModal.hidden = true;
            modal.hidden = false;
            backdrop.hidden = false;

            if (currentRoom.slug) {
                try {
                    const res = await fetch(`/api/rooms/${encodeURIComponent(currentRoom.slug)}/availability`);
                    if (res.ok) {
                        const data = await res.json();
                        const apiCap = parseInt(data.capacity ?? data.Capacity ?? "", 10);
                        if (apiCap > 0) {
                            currentRoom.capacity = apiCap;
                            populateGuests(currentRoom.capacity);
                        }

                        const apiRate = parseRate(data.nightly_rate ?? data.NightlyRate ?? data.rate);
                        if (apiRate > 0) {
                            currentRoom.rate = apiRate;
                            metaEl.textContent = `Up to ${currentRoom.capacity} ${currentRoom.capacity === 1 ? "guest" : "guests"} · €${currentRoom.rate.toFixed(2)} / night`;
                            updateSummary();
                        }

                        unavailableSet = expandRangesToSet(data.unavailable);
                        renderCalendar();
                    }
                } catch (_) {}
            }
        }

        function closeBookingModal() {
            modal.hidden = true;
            if (authModal) authModal.hidden = true;
            backdrop.hidden = true;
            pendingPayload = null;
            authMode = null;
        }

        async function submitReservation(payload) {
            submitBtn.disabled = true;
            if (authSubmitBtn) authSubmitBtn.disabled = true;
            try {
                const res = await fetch("/api/reservations", {
                    method: "POST",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify(payload),
                });
                const data = await res.json();

                if (!res.ok) {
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

                if (data.ticket_url) {
                    window.location.href = data.ticket_url;
                    return;
                }
                setFeedback(`Reservation submitted. Ticket: ${data.ticket_token}`, false);
            } catch (_) {
                setFeedback("Network error while submitting reservation.");
            } finally {
                submitBtn.disabled = false;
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

            if (!selectedStart || !selectedEnd) {
                setFeedback("Please select both a check-in and check-out date on the calendar.");
                return;
            }

            const isLoggedIn = form.dataset.loggedIn === "true";
            const payload = {
                slug: slugInput.value,
                check_in: selectedStart,
                check_out: selectedEnd,
                guests: parseInt(guestsSelect.value, 10) || 1,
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