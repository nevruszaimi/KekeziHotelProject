(() => {
    const button = document.getElementById("travel-toggle");
    if (!button) return;
    const status = document.getElementById("travel-status");
    const tips = document.getElementById("travel-tips");
    let watch = null;
    let session = 0;

    function stop(message) {
        session++;
        if (watch !== null) navigator.geolocation.clearWatch(watch);
        watch = null;
        button.textContent = "Start nearby tips";
        status.textContent = message;
        tips.replaceChildren();
    }
    button.addEventListener("click", () => {
        if (watch !== null) return stop("Stopped.");
        if (!window.isSecureContext || !navigator.geolocation) return stop("Location needs HTTPS and browser support. You can still browse the guides.");
        if (!document.querySelector("#travel input:checked")) return stop("Choose a stop first.");
        const active = ++session;
        const shown = new Set();
        button.textContent = "Stop nearby tips";
        status.textContent = "Waiting for your location...";
        try {
            watch = navigator.geolocation.watchPosition(({coords}) => {
                if (session !== active) return;
                if (coords.accuracy > 1000) {
                    status.textContent = "Waiting for a more accurate position.";
                    return;
                }
                status.textContent = "Nearby tips active in this tab.";
                const rad = Math.PI / 180;
                for (const box of document.querySelectorAll("#travel input:checked")) {
                    if (shown.has(box)) continue;
                    const {lat, lon, radius, tip} = box.dataset;
                    const a = Math.sin((coords.latitude - lat)*rad/2)**2 +
                        Math.cos(coords.latitude*rad)*Math.cos(lat*rad)*Math.sin((coords.longitude - lon)*rad/2)**2;
                    if (12742 * Math.asin(Math.min(1, Math.sqrt(a))) > Number(radius)) continue;
                    shown.add(box);
                    const note = document.createElement("p");
                    note.textContent = box.value + " nearby. " + tip;
                    tips.prepend(note);
                }
            }, error => {
                if (active === session) stop(error.code === 1 ? "Permission denied. Browse the guides without location." : "Location unavailable. Try again when ready.");
            }, {timeout: 30000, maximumAge: 15000});
        } catch { stop("Location unavailable."); }
    });
    document.addEventListener("visibilitychange", () => {
        if (document.hidden && watch !== null) stop("Paused when you left the page. Start again when ready.");
    });
    window.addEventListener("pagehide", () => stop("Stopped."));
})();
