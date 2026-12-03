document.addEventListener("DOMContentLoaded", () => {
    const enableSoundBtn = document.getElementById("enable-sound-btn");
    const soundStatus = document.getElementById("sound-status");
    const alertBanner = document.getElementById("proximity-alert-banner");
    const alertGuestName = document.getElementById("alert-guest-name");
    const alertGuestDetails = document.getElementById("alert-guest-details");
    const dismissAlertBtn = document.getElementById("dismiss-alert-btn");
    const radarStatus = document.getElementById("radar-status");
    const arrivalsList = document.getElementById("active-arrivals-list");

    let audioCtx = null;
    let soundEnabled = false;
    const arrivals = new Map();

    const playArrivalChime = () => {
        if (!soundEnabled || !audioCtx) {
            return;
        }
        if (audioCtx.state === "suspended") {
            audioCtx.resume().catch(() => {});
        }

        const now = audioCtx.currentTime;
        const notes = [587.33, 880];

        notes.forEach((freq, idx) => {
            const osc = audioCtx.createOscillator();
            const gain = audioCtx.createGain();
            osc.type = "sine";
            osc.frequency.setValueAtTime(freq, now + idx * 0.16);

            gain.gain.setValueAtTime(0.001, now + idx * 0.16);
            gain.gain.exponentialRampToValueAtTime(0.18, now + idx * 0.16 + 0.03);
            gain.gain.exponentialRampToValueAtTime(0.0001, now + idx * 0.16 + 0.45);

            osc.connect(gain);
            gain.connect(audioCtx.destination);
            osc.start(now + idx * 0.16);
            osc.stop(now + idx * 0.16 + 0.48);
        });
    };

    if (enableSoundBtn) {
        enableSoundBtn.addEventListener("click", () => {
            const AudioContextClass = window.AudioContext || window.webkitAudioContext;
            if (!AudioContextClass) {
                return;
            }
            if (!audioCtx) {
                audioCtx = new AudioContextClass();
            }
            audioCtx.resume().then(() => {
                soundEnabled = true;
                if (soundStatus) {
                    soundStatus.textContent = "Sound: Enabled";
                    soundStatus.classList.add("active");
                }
                playArrivalChime();
            }).catch(() => {});
        });
    }

    if (dismissAlertBtn && alertBanner) {
        dismissAlertBtn.addEventListener("click", () => {
            alertBanner.hidden = true;
        });
    }

    const renderArrivals = () => {
        if (!arrivalsList) {
            return;
        }
        if (arrivals.size === 0) {
            arrivalsList.innerHTML = '<div class="empty-note">No guests currently sharing live location.</div>';
            return;
        }

        arrivalsList.innerHTML = "";
        arrivals.forEach((item) => {
            const row = document.createElement("div");
            row.className = "arrival-item";
            const distText = typeof item.distanceMeters === "number"
                ? `${Math.round(item.distanceMeters)} m away`
                : "Updating distance";
            row.innerHTML = `<strong>${item.guestName || "Guest"}</strong> — ${distText} (${item.lat.toFixed(5)}, ${item.lng.toFixed(5)})`;
            arrivalsList.appendChild(row);
        });
    };

    const triggerProximityPopup = (payload) => {
        if (!alertBanner) {
            return;
        }
        if (alertGuestName) {
            alertGuestName.textContent = `${payload.guestName || "Guest"} is nearby`;
        }
        if (alertGuestDetails) {
            const meters = typeof payload.distanceMeters === "number" ? `${Math.round(payload.distanceMeters)} meters` : "close";
            alertGuestDetails.textContent = `Approximately ${meters} from Hotel Kekezi (${payload.lat.toFixed(5)}, ${payload.lng.toFixed(5)}).`;
        }
        alertBanner.hidden = false;
        playArrivalChime();
    };

    const connectHostSocket = () => {
        const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
        const wsUrl = `${protocol}//${window.location.host}/ws/host`;
        const socket = new WebSocket(wsUrl);

        socket.addEventListener("open", () => {
            if (radarStatus) {
                radarStatus.textContent = "Connected — listening for guest arrivals";
            }
        });

        socket.addEventListener("message", (event) => {
            let data = null;
            try {
                data = JSON.parse(event.data);
            } catch (_) {
                return;
            }
            if (!data || typeof data.lat !== "number" || typeof data.lng !== "number") {
                return;
            }

            const key = String(data.bookingId || data.guestName || "guest");
            arrivals.set(key, data);
            renderArrivals();

            if (data.nearby) {
                triggerProximityPopup(data);
            }
        });

        socket.addEventListener("close", () => {
            if (radarStatus) {
                radarStatus.textContent = "Disconnected — reconnecting...";
            }
            setTimeout(connectHostSocket, 3000);
        });
    };

    connectHostSocket();
});