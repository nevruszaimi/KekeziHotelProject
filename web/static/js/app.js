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
});