// A login redirect inherits the notification fragment. Restore it once after sign-in.
try {
    if(location.pathname==="/login" && /^#stay-\d+$/.test(location.hash)){
        sessionStorage.setItem("requestedStay",location.hash);
    } else if(location.pathname==="/host"){
        const stay=sessionStorage.getItem("requestedStay");
        sessionStorage.removeItem("requestedStay");
        if(!location.hash && /^#stay-\d+$/.test(stay))location.hash=stay;
    }
} catch { /* Storage can be unavailable in private browsing. */ }
if ("serviceWorker" in navigator && isSecureContext) {
    navigator.serviceWorker.register("/sw.js").catch(() => {
        const msg = document.querySelector("#device-status");
        if (msg) msg.textContent = "Installation unavailable in this browser.";
    });
}
window.addEventListener("beforeinstallprompt", event => {
    const install = document.querySelector("#install");
    if (!install) return;
    event.preventDefault();
    install.hidden = false;
    install.onclick = async () => {
        await event.prompt();
        install.hidden = true;
    };
});
if(location.pathname==="/rooms" && location.search==="?verified=1"){
    const notice=document.createElement("p");
    notice.className="panel";
    notice.setAttribute("role","status");
    notice.textContent="Email verified. Choose a room to request a stay.";
    document.querySelector("main")?.prepend(notice);
}
window.addEventListener("pageshow", event => {
    if (event.persisted && /^\/(host|ticket|my-stay)/.test(location.pathname)) location.reload();
});
