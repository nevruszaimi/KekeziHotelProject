const cacheName = "kekezi-shell-v2";
const assets = [
    "/static/offline.html",
    "/static/images/hotel-logo-dark-192.png",
    "/static/images/hotel-logo-dark-512.png",
    "/static/images/hotel-logo-dark-64.png",
    "/static/images/hotel-logo-white-64.png",
    "/static/images/hotel-logo-white-180.png"
];
self.addEventListener("install", event => event.waitUntil(
    caches.open(cacheName).then(cache => cache.addAll(assets)).then(() => self.skipWaiting())
));
self.addEventListener("activate", event => event.waitUntil((async () => {
    for (const name of await caches.keys()) {
        if (name.startsWith("kekezi-shell-") && name !== cacheName) await caches.delete(name);
    }
    await self.clients.claim();
})()));
self.addEventListener("fetch", event => {
    const req = event.request;
    const url = new URL(req.url);
    if (url.origin !== location.origin) return;
    if (req.mode === "navigate") {
        event.respondWith(fetch(req).catch(async () => new Response(await (await caches.match(assets[0])).text(), {
            status: 503, headers: {"Content-Type":"text/html; charset=utf-8","Cache-Control":"no-store"}
        })));
    } else if (req.method === "GET" && assets.includes(url.pathname)) {
        event.respondWith(caches.match(req).then(hit => hit || fetch(req)));
    }
});
// Persist only the highest event number per stay, never guest data.
async function reportPush(stage){
    try{
        const windows=await self.clients.matchAll({type:"window",includeUncontrolled:true});
        for(const client of windows)if(new URL(client.url).pathname==="/host")client.postMessage({type:"hotel-push",stage});
    }catch{ /* Reporting is optional for a closed PWA. */ }
}
let showing=Promise.resolve();
self.addEventListener("push", event => {
    showing=showing.catch(()=>{}).then(async()=>{
        let data={};
        try { data=event.data.json(); } catch {}
        const path=/^\/host#stay-\d+$/.test(data.url)?data.url:"/host";
        const key="/push-receipts/"+path.split("#")[1];
        const cache=await caches.open("kekezi-receipts").catch(()=>null);
        const prior=await cache?.match(key).catch(()=>null);
        const tracked=Number.isSafeInteger(data.eventId)&&path!=="/host";
        if(tracked && prior && Number(await prior.text().catch(()=>""))>=data.eventId)return reportPush("duplicate");
        await self.registration.showNotification("Kekezi Hotel",{
            body:data.body||"Open the dashboard for an update.",
            tag:path,icon:assets[1],data:path
        });
        if(tracked)await cache?.put(key,new Response(String(data.eventId))).catch(()=>{});
        await reportPush("shown");
    }).catch(async()=>{
        await reportPush("failed");
        console.warn("Hotel notification display failed");
    });
    event.waitUntil(showing);
});
self.addEventListener("pushsubscriptionchange",event=>{
    event.waitUntil((async()=>{
        const sub=event.newSubscription || await self.registration.pushManager.subscribe(event.oldSubscription.options);
        const save=(method,value)=>fetch("/host/subscription",{method,redirect:"error",headers:{"Content-Type":"application/json"},body:JSON.stringify(value)});
        if((await save("POST",sub)).status!==204)throw Error();
        if(event.oldSubscription && event.oldSubscription.endpoint!==sub.endpoint)
            await save("DELETE",event.oldSubscription);
    })().catch(()=>reportPush("renewal")));
});
self.addEventListener("notificationclick", event => {
    event.notification.close();
    const path = event.notification.data;
    event.waitUntil(self.clients.openWindow(/^\/host#stay-\d+$/.test(path) ? path : "/host"));
});
