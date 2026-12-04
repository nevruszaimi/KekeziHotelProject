document.addEventListener("DOMContentLoaded", () => {
    const toggleBtn = document.getElementById("nav-drawer-toggle");
    const closeBtn = document.getElementById("nav-drawer-close");
    const drawer = document.getElementById("nav-drawer");
    const backdrop = document.getElementById("nav-drawer-backdrop");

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
            setDrawerOpen(false);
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
    const hotelMap = document.getElementById("hotel-map");

    if (directionsBtn && directionPanel) {
        directionsBtn.addEventListener("click", () => {
            const isHidden = directionPanel.hidden;
            directionPanel.hidden = !isHidden;
            if (hotelMap) {
                hotelMap.dataset.mode = isHidden ? "route" : "pin";
            }
        });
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

        let currentRoom = { id: "", slug: "", name: "", capacity: 1, rate: 0 };
        let unavailableSet = new Set();
        let viewYear, viewMonth;
        let selectedStart = null;
        let selectedEnd = null;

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
                // For reservations, check_out day itself is typically available for next check-in;
                // for manual/iCal blocks, treat start_date..end_date inclusively or up to end.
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

            // Monday = 0 .. Sunday = 6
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

        async function openBookingModal(triggerEl) {
            currentRoom = {
                id: triggerEl.dataset.roomId || "",
                slug: triggerEl.dataset.roomSlug || "",
                name: triggerEl.dataset.roomName || "Room",
                capacity: parseInt(triggerEl.dataset.roomCapacity || "1", 10) || 1,
                rate: parseFloat(triggerEl.dataset.roomRate || "0") || 0,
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

            modal.hidden = false;
            backdrop.hidden = false;

            if (currentRoom.slug) {
                try {
                    const res = await fetch(`/api/rooms/${encodeURIComponent(currentRoom.slug)}/availability`);
                    if (res.ok) {
                        const data = await res.json();
                        if (data.capacity) {
                            currentRoom.capacity = data.capacity;
                            populateGuests(data.capacity);
                        }
                        if (typeof data.nightly_rate === "number" && data.nightly_rate > 0) {
                            currentRoom.rate = data.nightly_rate;
                            metaEl.textContent = `Up to ${currentRoom.capacity} ${currentRoom.capacity === 1 ? "guest" : "guests"} · €${currentRoom.rate.toFixed(2)} / night`;
                        }
                        unavailableSet = expandRangesToSet(data.unavailable);
                        renderCalendar();
                    }
                } catch (_) {
                    // Keep modal functional even if availability fetch fails locally
                }
            }
        }

        function closeBookingModal() {
            modal.hidden = true;
            backdrop.hidden = true;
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

            const payload = {
                slug: slugInput.value,
                check_in: selectedStart,
                check_out: selectedEnd,
                guests: parseInt(guestsSelect.value, 10) || 1,
                guest_name: document.getElementById("booking-guest-name").value.trim(),
                guest_email: document.getElementById("booking-guest-email").value.trim(),
                guest_phone: document.getElementById("booking-guest-phone").value.trim(),
                notes: document.getElementById("booking-notes").value.trim(),
            };

            submitBtn.disabled = true;
            try {
                const res = await fetch("/api/reservations", {
                    method: "POST",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify(payload),
                });
                const data = await res.json();
                if (!res.ok) {
                    setFeedback(data.error || "Could not create reservation.");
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
            }
        });
    })();
});