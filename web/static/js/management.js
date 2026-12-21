(() => {
    const $ = id => document.getElementById(id);
    const list = selector => [...document.querySelectorAll(selector)];
    const desk = $("desk");
    const today = new Intl.DateTimeFormat("sv-SE", {timeZone:"Europe/Tirane"}).format(new Date());
    let stays = list(".js-host-booking-item").map(el => el.dataset);
    let blocks = list(".range").map(el => el.dataset);
    const rooms = [...$("unit").options];
    const committed = b => ["accepted","confirmed"].includes(b.status);
    const present = (b, day) => b.checkIn <= day && day < b.checkOut;
    const perDate = (id, day) => stays.filter(b => b.roomId === id && present(b,day));
    const blocked = (id, day) => blocks.filter(b => b.room === id && b.start <= day && day <= b.end);
    const add = (container, tag, text, cls = "") => {
        const el = document.createElement(tag);
        el.className = cls;
        el.textContent = text;
        container.append(el);
        return el;
    };
    function link(container,b,label) {
        add(container,"a",label+" · "+b.guestName+" · "+b.roomName,"line").href="#stay-"+b.id;
    }
    function reason(room,date) {
        if (room.dataset.active !== "true") return "inactive";
        if (blocked(room.value,date).length) return "blocked";
        return perDate(room.value,date).find(b => committed(b)||["pending","verifying"].includes(b.status))?.status || "available";
    }
    function overview(){
        for(const id of ["numbers","movements","upcoming","room-state"]) $(id).replaceChildren();
        const occupied = stays.filter(b => committed(b) && present(b,today) && rooms.some(r=>r.value===b.roomId && r.dataset.active==="true"));
        const arrivals = stays.filter(b => committed(b) && b.checkIn === today);
        const departures = stays.filter(b => committed(b) && b.checkOut === today);
    const active = rooms.filter(r=>r.dataset.active==="true");
    const available = rooms.filter(r=>reason(r,today)==="available");
    $("local-day").textContent="Today in Gjirokastër · "+today;
    for (const [caption,value] of [["Occupancy",occupied.length+" / "+active.length],["Arriving",arrivals.length],["Departing",departures.length],["Available",available.length],["Unavailable",rooms.length-available.length]]) {
        const card=add($("numbers"),"div","","metric");
        add(card,"small",caption);
        add(card,"strong",value);
    }
    for (const b of arrivals) link($("movements"),b,"In");
    for (const b of departures) link($("movements"),b,"Out");
    for (const b of stays.filter(b=>committed(b)&&b.checkIn>today).sort((a,b)=>a.checkIn.localeCompare(b.checkIn)).slice(0,6)) link($("upcoming"),b,b.checkIn);
    for (const id of ["movements","upcoming"]) if (!$(id).childElementCount) add($(id),"p","No scheduled stays.");
    for (const room of rooms) {
        const btn=add($("room-state"),"button",room.text,"line");
        const state=reason(room,today);
        add(btn,"span",state,"pill "+state);
        btn.onclick=()=>{$("unit").value=room.value;location.hash="calendar";render();};
    }
    list("time[datetime]").forEach(t=>t.textContent=new Date(t.dateTime).toLocaleString("en-GB",{timeZone:"Europe/Tirane",dateStyle:"medium",timeStyle:"short"}));
    }
    overview();
    function filter() {
        let n=0;
        for(const b of stays) {
            const row=$("stay-"+b.id);
            const visible=(!$("status").value||b.status===$("status").value)&&
                (!$("filter-room").value||b.roomId===$("filter-room").value)&&
                (!$("day").value||present(b,$("day").value)||b.checkOut===$("day").value)&&
                row.textContent.toLowerCase().includes($("guest").value.toLowerCase().trim());
            row.hidden=!visible;
            if (visible) n++;
        }
        $("matches").textContent=n+" matching reservations";
    }
    list(".filters input,.filters select").forEach(input=>input.oninput=filter);
    filter();
    let month=new Date(today.slice(0,7)+"-01T00:00:00Z");
    let date=today;
    function render(preserve = false) {
        const room=$("unit").selectedOptions[0];
        if (!room) return;
        const id=room.value, grid=$("month-days");
        grid.replaceChildren();
        $("month").textContent=month.toLocaleDateString("en-GB",{month:"long",year:"numeric",timeZone:"UTC"});
        for(const name of ["Mo","Tu","We","Th","Fr","Sa","Su"]) add(grid,"small",name);
        for(let i=0;i<(month.getUTCDay()+6)%7;i++) add(grid,"span","");
        const d=new Date(month);
        while (d.getUTCMonth()===month.getUTCMonth()) {
            const day=d.toISOString().slice(0,10), state=reason(room,day);
            const cancelled=perDate(id,day).some(b=>b.status==="cancelled");
            const btn=add(grid,"button",d.getUTCDate(),state+(cancelled?" cancelled":""));
            btn.setAttribute("aria-label",day+" "+state+(cancelled?" (previous cancellation)":""));
            btn.setAttribute("aria-pressed",day===date);
            btn.onclick=()=>{date=day;render();};
            d.setUTCDate(d.getUTCDate()+1);
        }
        const panel=$("inspection");
        panel.replaceChildren();
        add(panel,"strong",date+" · "+reason(room,date));
        for (const b of perDate(id,date)) link(panel,b,b.status);
        for (const b of blocked(id,date)) add(panel,"p",b.source+" · "+b.start+" through "+b.end);
        if (preserve === true) return;
        const form=document.querySelector(".block-form");
        form.elements.room_id.value=id;
        form.elements.start_date.value=date;
        form.elements.end_date.value=date;
    }
    $("unit").onchange=render;
    for (const [key,delta] of [["prev",-1],["next",1]]) $(key).onclick=()=>{
        month.setUTCMonth(month.getUTCMonth()+delta);
        date=month.toISOString().slice(0,10);
        render();
    };
    render();
    function route(){
        const hash=location.hash.slice(1);
        const target=/^stay-\d+$/.test(hash)?$(hash):null;
        const section=target?"stays":hash==="calendars"?"settings":(["calendar","stays","rooms","settings"].includes(hash)?hash:"today");
        list("[data-panel]").forEach(p=>p.hidden=p.dataset.panel!==section);
        list(".desk-nav a").forEach(a=>a.setAttribute("aria-current",a.hash==="#"+section?"page":"false"));
        if(target){
            list(".filters input,.filters select").forEach(el=>el.value="");
            filter();target.open=true;
        }
        if(target||hash==="calendars") (target||$("calendars")).scrollIntoView({block:"center"});
        else window.scrollTo(0,0);
    }
    window.addEventListener("hashchange",route);route();
    if(location.search.includes("saved=1")) $("notice").textContent="Changes saved.";
    // Apply just the authoritative reservation sections. Keep the active tab,
    // open details, filters, calendar selection and unsaved edits in place.
    function applyInventory(page){
        const opened=list(".stay-row[open]").map(el=>el.id);
        const ids=["host-bookings-source","stay-list","activity","block-list","delivery-warnings"];
        if(!ids.every(id=>page.getElementById(id)))throw Error("Missing reservation sections");
        for(const id of ids) $(id).replaceChildren(...page.getElementById(id).childNodes);
        for(const id of opened) if($(id)) $(id).open=true;
        stays=list(".js-host-booking-item").map(el=>el.dataset);
        blocks=list(".range").map(el=>el.dataset);
        overview();
        filter();
        render(true);
        document.dispatchEvent(new Event("inventory-updated"));
    }
    const connection=$("connection");
    let stream, busy=false, again=false, retry, reconnect;
    async function refresh(){
        again=true;
        if(busy)return;
        busy=true;
        clearTimeout(retry);
        try{
            while(again){
                again=false;
                const res=await fetch("/host",{cache:"no-store",signal:AbortSignal.timeout(15000)});
                if(res.redirected){
                    clearTimeout(reconnect);
                    stream?.close();
                    location.replace("/login?next=/host");
                    return;
                }
                if(!res.ok)throw Error("Unavailable");
                applyInventory(new DOMParser().parseFromString(await res.text(),"text/html"));
                if(stream?.readyState===1)connection.textContent="Live updates connected";
            }
        }catch{
            connection.textContent="Could not update reservations. Retrying…";
            retry=setTimeout(refresh,5000);
        }finally{busy=false;}
    }
    function connect(){
        clearTimeout(reconnect);
        stream?.close();
        stream=new EventSource("/host/events");
        stream.addEventListener("inventory",refresh);
        stream.onerror=()=>{
            connection.textContent="Live updates interrupted. Reconnecting…";
            if(stream.readyState===2){
                reconnect=setTimeout(connect,5000);
                refresh();
            }
        };
    }
    document.addEventListener("inventory-saved",refresh);
    if("EventSource" in window){
        window.addEventListener("online",connect);
        window.addEventListener("pagehide",()=>{
            clearTimeout(reconnect);
            clearTimeout(retry);
            stream?.close();
        });
        document.addEventListener("visibilitychange",()=>{if(!document.hidden)connect();});
        connect();
    }
    else connection.textContent="Live updates require a browser with EventSource.";
    async function setup(){
        const button=$("subscribe"), test=$("test-push"), status=$("device-status"), delivery=$("delivery-status");
        if(!isSecureContext || !("serviceWorker" in navigator && "PushManager" in window && "Notification" in window)){
            status.textContent="Web Push unavailable. Use HTTPS and a supported browser. On iPhone, open the installed Home Screen app.";
            return;
        }
        const reg=await Promise.race([
            navigator.serviceWorker.ready,
            new Promise((_,reject)=>setTimeout(()=>reject(Error()),12000))
        ]);
        if(!reg.active || new URL(reg.scope).pathname!=="/"){
            status.textContent="The hotel service worker is not active at the site root.";
            return;
        }
        const key=desk.dataset.key;
        let sub, registered=false, busy=false;
        function controls(){
            button.disabled=busy||(!key&&!sub);
            button.textContent=(registered || (sub && !key)) ? "Disable notifications" : sub ? "Retry registration" : "Enable notifications";
            test.disabled=busy||!registered;
        }
        function sameKey(subscription){
            const current=subscription?.options?.applicationServerKey;
            return !current || btoa(String.fromCharCode(...new Uint8Array(current))).replaceAll("+","-").replaceAll("/","_").replace(/=+$/,"")===key;
        }
        async function request(path,method,value){
            return fetch("/host/subscription"+path,{method,redirect:"error",headers:{"Content-Type":"application/json"},
                body:JSON.stringify(value),signal:AbortSignal.timeout(15000)});
        }
        async function remove(){
            const res=await request("","DELETE",{endpoint:sub.endpoint});
            if(res.status!==204)throw Error();
            registered=false;
            await sub.unsubscribe();
            sub=null;
        }
        async function reconcile(action="check"){
            if(busy)return;
            busy=true;
            registered=false;
            controls();
            status.textContent="Checking browser and server registration…";
            try{
                // Prompt only during a direct user gesture, before any network requests.
                if(action==="enable" && Notification.permission==="default")await Notification.requestPermission();
                sub=await reg.pushManager.getSubscription();
                if(action==="disable"){
                    if(sub)await remove();
                    status.textContent="Notifications disabled on this device.";
                    return;
                }
                if(!key){
                    status.textContent="Server push configuration unavailable. This device cannot receive updates.";
                    return;
                }
                if(Notification.permission!=="granted"){
                    status.textContent=Notification.permission==="denied"?"Notifications blocked. Allow them in browser or device settings.":"Enable notifications to register this device.";
                    return;
                }
                if(sub && (!sameKey(sub)||(sub.expirationTime && sub.expirationTime<=Date.now()))){
                    if(action!=="enable"){
                        status.textContent="The device subscription expired or its server key changed. Retry registration.";
                        return;
                    }
                    await remove();
                }
                if(!sub && action==="enable"){
                    const bytes=Uint8Array.from(atob(key.replaceAll("-","+").replaceAll("_","/")),c=>c.charCodeAt(0));
                    sub=await reg.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:bytes});
                }
                if(!sub){
                    status.textContent="Permission granted. Enable notifications to register this device.";
                    return;
                }
                const res=await request("","POST",sub);
                if(res.status!==204){
                    status.textContent="Server registration failed (HTTP "+res.status+"). Check the server logs and retry.";
                    return;
                }
                registered=true;
                status.textContent="Device subscribed. Server registration confirmed.";
            }catch{
                status.textContent="Registration unconfirmed. Check sign-in, connection and notification permissions.";
            }finally{busy=false;controls();}
        }
        button.onclick=()=>reconcile((registered || (sub && !key)) ? "disable" : "enable");
        test.onclick=async()=>{
            if(!registered||busy)return;
            busy=true;controls();
            delivery.textContent="Sending test…";
            try{
                const res=await request("/test","POST",{endpoint:sub.endpoint});
                if(res.status===410 || res.status===404){
                    registered=false;
                    status.textContent="Device expired or missing on the server. Register it again.";
                    if(res.status===410){await sub.unsubscribe();sub=null;}
                }
                if(!res.ok)delivery.textContent="Test failed (HTTP "+res.status+"). Check the provider status in server logs.";
                else if(delivery.textContent==="Sending test…")delivery.textContent="Provider accepted the test. Waiting for browser confirmation.";
            }catch{delivery.textContent="Could not confirm test delivery. Check sign-in and connectivity.";}
            finally{busy=false;controls();}
        };
        navigator.serviceWorker.addEventListener("message",event=>{
            const stages={
                shown:"Browser confirmed notification display.",
                failed:"Browser received a push but could not display it. Check device permissions.",
                duplicate:"Browser suppressed a duplicate or older reservation alert.",
                renewal:"Device renewal needs confirmation. Retry registration."
            };
            if(event.data?.type!=="hotel-push"||!Object.hasOwn(stages,event.data.stage))return;
            delivery.textContent=stages[event.data.stage];
            if(event.data.stage==="renewal"){registered=false;controls();}
        });
        window.addEventListener("online",()=>reconcile());
        document.addEventListener("visibilitychange",()=>{if(!document.hidden)reconcile();});
        await reconcile();
    }
    setup().catch(()=>{$("device-status").textContent="Check installation and browser permissions.";});
})();
