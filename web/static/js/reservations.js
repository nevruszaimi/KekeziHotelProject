(() => {
    const panel = document.getElementById("reservations");
    if (!panel) return;
    const feedback = document.getElementById("stay-feedback");
    let busy = false, dirty = false, stream, retry;
    async function sync() {
        dirty = true;
        if (busy) return;
        busy = true;
        clearTimeout(retry);
        try {
            while (dirty) {
                dirty = false;
                const response = await fetch(location.pathname, {cache:"no-store", signal:AbortSignal.timeout(15000)});
                if (response.redirected || [401,403,404].includes(response.status)) {
                    stream?.close();
                    panel.replaceChildren();
                    location.replace("/my-stay");
                    return;
                }
                if (!response.ok) throw Error();
                const doc = new DOMParser().parseFromString(await response.text(), "text/html");
                const fresh = doc.getElementById("reservations");
                if (!fresh) throw Error();
                if (panel.innerHTML !== fresh.innerHTML) panel.replaceChildren(...fresh.childNodes);
            }
        } catch {
            retry = setTimeout(sync, 10000);
        } finally { busy = false; }
    }
    panel.addEventListener("submit", async event => {
        const form = event.target;
        event.preventDefault();
        if (!confirm("Cancel this reservation and release the room? This cannot be undone.")) return;
        const button = form.querySelector("button");
        button.disabled = true;
        feedback.textContent = "Cancelling…";
        try {
            const result = await fetch(form.action, {method:"POST"});
            if (!result.ok || !result.redirected || new URL(result.url).pathname !== "/my-stay") throw Error();
            feedback.textContent = "Reservation cancelled.";
        } catch {
            feedback.textContent = "Cancellation could not be confirmed. Check your reservation before retrying.";
        } finally {
            button.disabled = false;
            sync();
        }
    });
    function connect() {
        stream?.close();
        if (!window.EventSource) return sync();
        stream = new EventSource("/my-stay/events");
        stream.addEventListener("inventory", sync);
        stream.onerror = () => { if (stream.readyState === EventSource.CLOSED) sync(); };
    }
    window.addEventListener("pagehide", () => { stream?.close(); clearTimeout(retry); });
    window.addEventListener("online", connect);
    document.addEventListener("visibilitychange", () => { if (!document.hidden) connect(); });
    connect();
})();