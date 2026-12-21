(() => {
    const motion = matchMedia("(prefers-reduced-motion: no-preference)");
    if (motion.matches && "IntersectionObserver" in window) {
        const observer = new IntersectionObserver(entries => {
            for (const entry of entries) {
                if (!entry.isIntersecting) continue;
                observer.unobserve(entry.target);
                entry.target.classList.add("entered");
            }
        }, {rootMargin:"0px 0px 32px"});
        document.querySelectorAll(".story header,.story article,.plan,.index .facility-icon-list,.index .direction-box,.room-thumb-link,.place-card,.guide-tip,.city .guide-photo,.bazaar img").forEach(el => observer.observe(el));
    }

    const drawer = document.querySelector("#nav-drawer");
    const toggle = document.querySelector("#nav-drawer-toggle");
    if (drawer && toggle) {
        const syncDrawer = () => {
            drawer.inert = drawer.getAttribute("aria-hidden") === "true";
            if (!drawer.inert) drawer.querySelector("button")?.focus({preventScroll:true});
            else if (drawer.contains(document.activeElement)) toggle.focus({preventScroll:true});
        };
        syncDrawer();
        new MutationObserver(syncDrawer).observe(drawer,{attributes:true,attributeFilter:["aria-hidden"]});
    }
})();
