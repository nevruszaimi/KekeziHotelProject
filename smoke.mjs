// End-to-end test with a disposable local Docker database. No npm packages.
import {execFileSync, spawn} from 'node:child_process';
import {randomBytes} from 'node:crypto';
import {mkdtempSync, writeFileSync, rmSync, readFileSync, existsSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import net from 'node:net';
import assert from 'node:assert/strict';
import {setTimeout as delay} from 'node:timers/promises';

const run = (exe,...args) => execFileSync(exe,args,{encoding:'utf8',windowsHide:true}).trim();
const tmp = mkdtempSync(join(tmpdir(),'kekezi-test-'));
const binary = join(tmp,process.platform==='win32'?'hotel.exe':'hotel');
const secret = () => randomBytes(32).toString('hex');
const password = secret(), token = secret();
let server, container, browser, socket;
const localhost='127.0.0.1';
const port = await new Promise(resolve=>{
    const probe=net.createServer();
    probe.listen(0,localhost,()=>{const p=probe.address().port;probe.close(()=>resolve(p));});
});
const messages=[],recipients=[],statusMail=[];
const smtpPassword=secret();
const testVapid=process.env.TEST_LOCAL_VAPID==="1";
let rejectNext=false;
const smtp=net.createServer(client=>{
    client.setEncoding('utf8');
    client.write('220 test SMTP\r\n');
    let input='',data=false,body='',authenticated=false,recipient='';
    client.on('data',chunk=>{
        input+=chunk;
        while(input.includes('\r\n')){
            const pos=input.indexOf('\r\n'),line=input.slice(0,pos);
            input=input.slice(pos+2);
            if(data){
                if(line!=='.'){body+=line+'\n';continue;}
                assert.ok(authenticated);
                assert.ok(body.includes('From: "Hotel SS KEKEZI" <mail@example.test>\n'));
                assert.ok(body.includes('To: '+recipient+'\n'));
                const update=body.match(/Subject: Reservation #(\d+) - (\w+)/);
                if(update){
                    assert.ok(!body.includes(smtpPassword)&&body.includes(base+"/my-stay"));
                    statusMail.push({id:Number(update[1]),status:update[2],recipient});
                }else{
                assert.ok(!body.includes('/verify#') && /Your verification code: [0-9]{6}\n/.test(body));
                assert.ok(!body.includes(smtpPassword));
                recipients.push(recipient);
                messages.push(body.match(/Your verification code: ([0-9]{6})/)?.[1]);
                }
                data=false;
            }
            if(line.startsWith('EHLO ')){client.write('250-localhost\r\n250 AUTH PLAIN\r\n');continue;}
            if(line.startsWith('AUTH PLAIN ')){
                authenticated=Buffer.from(line.slice(11),'base64').toString()==='\0mail@example.test\0'+smtpPassword;
                client.write(authenticated?'235 OK\r\n':'535 denied\r\n');continue;
            }
            if(line.startsWith('MAIL FROM:')) assert.ok(line.startsWith('MAIL FROM:<mail@example.test>'));
            if(line.startsWith('RCPT TO:')){
                assert.equal(recipient,'');
                recipient=line.match(/<([^>]+)>/)[1];
                assert.notEqual(recipient,'mail@example.test');
                if(rejectNext){rejectNext=false;client.write('550 Rejected\r\n');continue;}
            }
            if(line==='DATA'){data=true;client.write('354 Message\r\n');continue;}
            if(line==='QUIT'){client.end('221 bye\r\n');return;}
            client.write('250 OK\r\n');
        }
    });
});
await new Promise(resolve=>smtp.listen(0,localhost,resolve));
const base='http://127.0.0.1:'+port;
async function waitFor(check) {
    for(let i=0;i<100;i++){
        try {if(await check()) return;} catch {}
        await delay(200);
    }
    throw Error('Timed out: '+check);
}
try {
    run('go','build','-mod=readonly','-o',binary,'./cmd/server');
    container=run('docker','run','--pull=never','--rm','-d','--tmpfs','/var/lib/postgresql/data','-p','127.0.0.1::5432','-e','POSTGRES_PASSWORD='+password,'postgres:16');
    const dbPort=run('docker','port',container,'5432/tcp').match(/^127\.0\.0\.1:(\d+)$/)[1];
    await waitFor(()=>run('docker','exec',container,'pg_isready','-h',localhost,'-U','postgres').includes('accepting connections'));
    const env={...process.env,BREVO_API_KEY:'',PUBLIC_URL:base,SMTP_ADDR:localhost+':'+smtp.address().port,SMTP_USER:'mail@example.test',SMTP_PASSWORD:smtpPassword,SMTP_FROM:'mail@example.test',SMTP_FROM_NAME:'Hotel SS KEKEZI',VAPID_SUBJECT:'host@example.test',VAPID_PUBLIC_KEY:testVapid?process.env.VAPID_PUBLIC_KEY:'',VAPID_PRIVATE_KEY:testVapid?process.env.VAPID_PRIVATE_KEY:'',DATABASE_URL:'host=127.0.0.1 port='+dbPort+' user=postgres password='+password+' dbname=postgres sslmode=disable TimeZone=Europe/Tirane',
        HOST_EMAIL:'host@example.test',HOST_PASSWORD:password,SESSION_SECRET:secret(),BIND_ADDRESS:localhost,PORT:String(port),COOKIE_SECURE:'false',
        KEKEZI_CALENDARS:JSON.stringify([{RoomID:1,Listing:'Unit one',Token:token}]),BOOKING_ICS_FEEDS:''};
    server=spawn(binary,[],{env,windowsHide:true,stdio:'inherit'});
    await waitFor(async()=>server.exitCode===null && (await fetch(base+'/')).ok);
    async function request(path,status=200,body,cookie=''){
        const r=await fetch(base+path,{redirect:'manual',method:body?'POST':'GET',body,headers:{cookie}});
        assert.equal(r.status,status,path.split('/')[1]+' HTTP '+r.status);
        return r;
    }
    for(const page of ['/','/rooms','/rooms/standard-double-room','/city','/city/gjirokaster-castle','/city/old-bazaar','/city/zekate-house','/city/tepelene','/login']){
        assert.match(await (await request(page)).text(),/<\/html>/);
    }
    await request('/host',303);
    await request('/private/calendar/bad',404);
    const sign=async (path,values)=>(await request(path,303,new URLSearchParams(values))).headers.get('set-cookie').split(';')[0];
    function context(response){
        const cookie=response.headers.get('set-cookie')?.split(';')[0];
        assert.ok(cookie?.startsWith('kekezi_verify='));
        return cookie;
    }
    const verify=(cookie,code)=>request('/verify',303,new URLSearchParams({code}),cookie);
    async function register(email){
        const registered=await request('/register',303,new URLSearchParams({first_name:'Test',last_name:'Guest',email,phone:'555',password,confirm_password:password}));
        assert.equal(recipients.shift(),email);
        const proof=messages.shift();
        assert.ok(proof);
        const verified=await verify(context(registered),proof);
        assert.equal(verified.headers.get("location"),"/rooms?verified=1");
        const cookie=verified.headers.get('set-cookie').split(';')[0];
        assert.ok(cookie.startsWith('kekezi_session='));
        const replay=await verify(context(registered),proof);
        assert.equal(replay.headers.get("set-cookie"),null);
        return cookie;
    }
    // Exercise the upgrade only on this run's disposable PostgreSQL container.
    const schedules={"standard-double-room":[[50,60],[60,60]],"economy-twin-room":[[45,55],[55,55]],"superior-triple-room-1":[[50,60,75],[60,60,70]],"superior-triple-room-2":[[50,60,75],[60,60,70]],"triple-room-city-view":[[50,60,75],[60,60,70]],"family-suite":[[60,65,75,90,105],[75,75,75,105,125]]};
    const sql = input => execFileSync('docker',['exec','-i',container,'psql','-X','-U','postgres','-v','ON_ERROR_STOP=1','-Atq'],{input,encoding:'utf8',windowsHide:true}).trim();
    const upgrade=readFileSync('internal/database/room_rates.sql','utf8');
    for(const [unit,[oldRates,prices]] of Object.entries(schedules)){
        const readRates=()=>sql("SELECT array_agg(o.nightly_rate::int ORDER BY o.guests) FROM room_occupancy_rates o JOIN rooms r ON o.room_id=r.id WHERE slug='"+unit+"'");
        assert.equal(readRates(),'{'+prices+'}');
        sql("UPDATE room_occupancy_rates SET nightly_rate=(ARRAY["+oldRates+"])[guests] WHERE room_id=(SELECT id FROM rooms WHERE slug='"+unit+"')");
        assert.match(sql(upgrade),new RegExp(unit));
        assert.equal(readRates(),'{'+prices+'}');
        for(const [index,price] of prices.entries()){
            const q=await (await request('/api/rooms/'+unit+'/quote?check_in=2099-03-28&check_out=2099-03-31&guests='+(index+1))).json();
            assert.equal(q.nightly_cents,price*100);
            assert.equal(q.total_cents,price*300);
        }
    }
    assert.equal(sql(upgrade),'');
    const signup=email=>new URLSearchParams({first_name:'Test',last_name:'Guest',email,phone:'555',password,confirm_password:password});
    await request('/register',400,signup('guest@child.mailinator.com'));
    assert.equal(messages.length,0);
    rejectNext=true;
    const retryEmail='hotel-test@yahoo.com';
    const failed=await request('/register',303,signup(retryEmail));
    assert.equal(failed.headers.get('location'),'/verify?failed=1');
    assert.equal(messages.length,0);
    const unverified=await request('/login',303,new URLSearchParams({email:retryEmail,password}));
    assert.equal(unverified.headers.get('location'),'/verify');
    const retryContext=context(unverified);
    const resend=()=>request('/verify/resend',303,new URLSearchParams(),retryContext);
    await resend();
    assert.equal(messages.length,0);
    sql("UPDATE verifications SET updated_at=now()-interval '2 minutes' WHERE user_id=(SELECT id FROM users WHERE email='hotel-test@yahoo.com')");
    await resend();
    await waitFor(()=>messages.length===1);
    assert.equal(recipients.shift(),retryEmail);
    const old=messages.shift();
    sql("UPDATE verifications SET updated_at=now()-interval '2 minutes' WHERE user_id=(SELECT id FROM users WHERE email='hotel-test@yahoo.com')");
    await resend();
    assert.equal(recipients.shift(),retryEmail);
    assert.equal((await verify(retryContext,old)).headers.get('location'),'/verify?invalid=1');
    sql("UPDATE verifications SET expires_at=now()-interval '1 minute', updated_at=now()-interval '16 minutes' WHERE user_id=(SELECT id FROM users WHERE email='hotel-test@yahoo.com')");
    assert.equal((await verify(retryContext,messages.shift())).headers.get('location'),'/verify?invalid=1');
    await resend();
    assert.equal(recipients.shift(),retryEmail);
    assert.equal((await verify(retryContext,messages.shift())).headers.get('location'),'/rooms?verified=1');
    await register('hotel-test@proton.me');
    await register('hotel-test@vivaldi.net');
    const guest=await register('hotel-test@outlook.com');
    const host=await sign('/login',{email:env.HOST_EMAIL,password});
    const slug='standard-double-room';
    const availability=async()=> (await request('/api/rooms/'+slug+'/availability')).json();
    const book=async (start,end,status)=>request('/api/reservations',status,JSON.stringify({slug,guests:1,check_in:start,check_out:end,notes:'Quiet room'}),guest);
    await book('2001-01-01','2001-01-02',400);
    await request('/host/events',303);
    await request('/host/events',303,null,guest);
    const connect=async cookie=>{
        const res=await request('/host/events',200,null,cookie);
        assert.match(res.headers.get("content-type"),/text\/event-stream/);
        const reader=res.body.pipeThrough(new TextDecoderStream()).getReader();
        return {close:()=>reader.cancel(),next:async()=>{
            const {value}=await Promise.race([reader.read(),delay(6500,null,{ref:false}).then(()=>{throw Error("No SSE update")})]);
            assert.match(value,/event: inventory\ndata: changed/);
            assert.ok(!value.includes('@'));
        }};
    };
    const devices=await Promise.all([host,await sign('/login',{email:env.HOST_EMAIL,password})].map(connect));
    const both=()=>Promise.all(devices.map(d=>d.next()));
    await both();
    const b=await (await book('2099-01-01','2099-01-03',201)).json();
    await both();
    assert.equal(b.total_cents,12000);
    assert.equal(b.nightly_cents,6000);
    await book('2099-01-02','2099-01-05',409);
    assert.equal((await availability()).unavailable.length,1);
    await request(b.ticket_url,303);
    await request(b.ticket_url,200,null,guest);
    const second=await register('other@example.test');
    assert.equal(sql("SELECT phone FROM users WHERE email='other@example.test'"),'555');
    await request('/register',303,signup('other@example.test'));
    assert.equal(messages.length,0);
    assert.equal(sql("SELECT count(*) FROM users WHERE email='other@example.test'"),'1');
    await request(b.ticket_url,404,null,second);
    const blocked={slug,check_in:'2099-01-01',check_out:'2099-01-03',guests:1,guest_phone:'555',guest_name:'Test Guest',guest_email:'rollback@example.test',password,confirm_password:password};
    await request('/api/reservations',409,JSON.stringify(blocked));
    await request('/api/reservations',422,JSON.stringify({...blocked,password:'',confirm_password:''}));
    await request('/my-stay',303);
    await request('/my-stay/events',403);
    await request('/my-stay/events',403,null,host);
    await request('/my-stay',200,null,host);
    const ownPage=async cookie=>(await request('/my-stay',200,null,cookie)).text();
    assert.ok((await ownPage(guest)).includes(b.ticket_url));
    assert.ok(!(await ownPage(second)).includes(b.ticket_url));
    const cancelOwn=(cookie,status)=>request('/my-stay/'+b.id+'/cancel',status,new URLSearchParams({status:'accepted'}),cookie);
    await cancelOwn('',403);
    await cancelOwn(host,403);
    await cancelOwn(second,404);
    await cancelOwn(guest,409);
    await request('/my-stay/'+b.id+'/accept',405,new URLSearchParams(),guest);
    await request('/host/bookings/'+b.id+'/accept',303,new URLSearchParams(),guest);
    await request('/host/subscription/test',303,'{}',guest);
    assert.match(await (await request('/host',200,null,host)).text(),/Quiet room/);
    await request('/host/rooms/'+slug+'/edit',200,null,host);
    await request('/host/blocks',400,new URLSearchParams({room_id:1,start_date:'bad',end_date:'bad'}),host);
    await request('/host/bookings/999999/accept',404,new URLSearchParams(),host);
    await request('/api/reservations',400,'{}{}');
    const feed=await (await request('/private/calendar/'+token)).text();
    assert.match(feed,/DTEND;VALUE=DATE:20990103/);
    assert.doesNotMatch(feed,/Quiet room|example.test|KEK-/);
    for(const [action,status] of [['accept',303],['decline',409],['cancel',303],['cancel',303],['accept',409]]){
        await request('/host/bookings/'+b.id+'/'+action,status,new URLSearchParams(),host);
        if(action==="accept" && status===303){
            const accepted=await ownPage(guest);
            for(const term of ["Reservation #"+b.id,"status-accepted",b.ticket_url,"/my-stay/"+b.id+"/cancel","120.00 total"])assert.ok(accepted.includes(term),term);
            await cancelOwn(second,404);
        }
        if(status===303 && (action==='accept'||action==='cancel') && !devices.done){
            await both();
            if(action==='cancel')devices.done=true;
        }
    }
    await Promise.all(devices.map(d=>d.close()));
    await waitFor(()=>statusMail.filter(m=>m.id===b.id).length>=3);
    assert.deepEqual(statusMail.filter(m=>m.id===b.id).map(m=>m.status),['pending','accepted','cancelled']);
    assert.ok(statusMail.every(m=>m.recipient==='hotel-test@outlook.com'));
    assert.equal((await availability()).unavailable.length,0);
    const edit = new URLSearchParams({name:'Updated room',capacity:2,rate_1:45,rate_2:60,amenities:'Private bath'});
    await request('/host/rooms/'+slug,303,edit,host);
    await request('/api/rooms/'+slug+'/availability',404);
    await request('/rooms/'+slug,404);
    edit.set('is_active','1');
    await request('/host/rooms/'+slug,303,edit,host);
    assert.match(await (await request(b.ticket_url,200,null,guest)).text(),/€120.00 total/);
    assert.equal(sql(upgrade),'');
    const stale=await request('/api/reservations',409,JSON.stringify({slug,guests:1,check_in:'2099-01-01',check_out:'2099-01-03',expected_total_cents:12000}),guest);
    assert.equal((await stale.json()).price_changed,true);
    assert.equal((await availability()).occupancy_rates['2'],60);
    rejectNext=true;
    const queued=await (await book('2099-01-01','2099-01-03',201)).json();
    await waitFor(()=>sql("SELECT count(*) FROM reservation_mails WHERE attempts=1")==="1");
    assert.match(await (await request(queued.ticket_url,200,null,guest)).text(),/status-pending/);
    sql("UPDATE reservation_mails SET next_attempt=now() WHERE attempts=1");
    await waitFor(()=>statusMail.some(m=>m.id===queued.id&&m.status==="pending"));
    const pending=await request('/api/reservations',202,JSON.stringify({...blocked,guest_phone:'+355 69 000 0000',notes:'Keep these dates',check_in:'2099-02-01',check_out:'2099-02-04'}));
    assert.equal((await pending.json()).status,'verifying');
    const retry=await request('/api/reservations',202,JSON.stringify({...blocked,confirm_password:''}));
    assert.equal((await retry.json()).verification_url,'/verify');
    context(retry);
    const heldBooking=()=>sql("SELECT b.id,b.status,b.check_in,b.check_out,b.guests,b.guest_notes,b.guest_phone,u.phone FROM bookings b JOIN users u ON u.id=b.user_id WHERE u.email='rollback@example.test'");
    const held=heldBooking();
    assert.match(held,/^\d+\|verifying\|2099-02-01\|2099-02-04\|1\|Keep these dates\|\+355 69 000 0000\|\+355 69 000 0000$/);
    assert.equal(recipients.shift(),blocked.guest_email);
    const proof=messages.shift();
    assert.ok(proof);
    const results=await Promise.all([1,2].map(()=>verify(context(pending),proof)));
    assert.equal(results.filter(r=>r.headers.has('set-cookie')).length,1);
    assert.ok(results.some(r=>r.headers.get('location').startsWith('/ticket/')));
    assert.equal(heldBooking(),held.replace('|verifying|','|pending|'));
    await request('/host/settings',303,new URLSearchParams({name:'Unauthorized'}),guest);
    await request('/host/subscription',303,'{}',guest);
    await request('/host/subscription',testVapid?400:503,'{"endpoint":"disabled"}',host);
    if(testVapid){
        const html=await (await request('/host',200,null,host)).text();
        assert.ok(html.includes(env.VAPID_PUBLIC_KEY)&&!html.includes(env.VAPID_PRIVATE_KEY));
    }
    await request('/host/rooms/'+slug+'/images',303,'bad',guest);
    await request('/host/settings',400,new URLSearchParams({name:'bad'}),host);
    const upload=async (blob,code)=>{
        const form=new FormData();form.set('images',blob,'room.png');
        await request('/host/rooms/'+slug+'/images',code,form,host);
    };
    await upload(new Blob(['fake'],{type:'image/png'}),400);
    await upload(new Blob([readFileSync('web/static/images/kekezi-192.png')],{type:'image/png'}),303);
    const imageURL=(await (await request('/host/rooms/'+slug+'/edit',200,null,host)).text()).match(/\/api\/room-images\/\d+/)[0];
    await request('/host/rooms/'+slug+'/gallery',303,new URLSearchParams({action:'main',photo:imageURL}),host);
    assert.ok((await (await request('/rooms')).text()).includes(imageURL));
    await request('/host/rooms/family-suite/gallery',404,new URLSearchParams({action:'remove',photo:imageURL}),host);
    assert.equal((await request(imageURL)).headers.get("Content-Type"),"image/jpeg");
    await request('/host/rooms/'+slug+'/gallery',303,new URLSearchParams({action:'remove',photo:imageURL}),host);
    await request(imageURL,404);
    const settings=new URLSearchParams({name:'Test Lodge',intro:'Test introduction',phone:'555',email:'info@example.test',address:'Test street',policies:'Test rules',check_in:'13:00',check_out:'09:00',latitude:'40.074306',longitude:'20.138139'});
    await request('/host/settings',303,settings,host);
    const home=await (await request('/')).text();
    for(const v of settings.values())assert.ok(home.includes(v),v);
    console.log('HTTP lifecycle, calendars, auth, guides and templates passed');
    if(process.env.TEST_BROWSER) {
        const profile=join(tmp,'browser');
        browser=spawn(process.env.TEST_BROWSER,['--headless','--disable-gpu','--no-first-run','--disable-background-networking','--remote-debugging-port=0','--user-data-dir='+profile,'about:blank'],{windowsHide:true,stdio:'ignore'});
        const active=join(profile,'DevToolsActivePort');
        await waitFor(()=>existsSync(active));
        const debugPort=readFileSync(active,'utf8').split(/\s/)[0];
        const pages=await (await fetch('http://127.0.0.1:'+debugPort+'/json/list')).json();
        socket=new WebSocket(pages.find(p=>p.type==='page').webSocketDebuggerUrl);
        await new Promise(resolve=>socket.onopen=resolve);
        let id=0, registrationId;
        const call=(method,params={})=>new Promise((resolve,reject)=>{
            const n=++id;
            const guard=setTimeout(()=>reject(Error("Browser timeout "+method)),10000);
            socket.onmessage=({data})=>{const msg=JSON.parse(data);
            if(msg.method==="ServiceWorker.workerRegistrationUpdated"){
                const own=msg.params.registrations.find(r=>r.scopeURL===base+"/"&&!r.isDeleted);
                if(own)registrationId=own.registrationId;
            }
            if(msg.id===n){clearTimeout(guard);msg.error?reject(Error(msg.error.message)):resolve(msg.result);}};
            socket.send(JSON.stringify({method,params,id:n}));
        });
        const js=async expression=>(await call('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true})).result.value;
        await call('Network.enable');
        await call('Network.setBlockedURLs',{urls:['https://*']});
        async function publicPage(path) {
            await call('Page.navigate',{url:base+path});
            await waitFor(()=>js('location.pathname==="'+path+'" && document.readyState==="complete" && !!document.querySelector("#nav-drawer-toggle")'));
            assert.ok(await js('document.documentElement.scrollWidth<=innerWidth+1'),path+" overflow");
            if(process.env.PUBLIC_SCREENSHOTS && ["/","/rooms","/rooms/"+slug,"/city/old-bazaar","/city/tepelene","/city/zekate-house","/city/gjirokaster-castle"].includes(path)){
                await delay(750);
                const width=await js("innerWidth");
                const shot=await call("Page.captureScreenshot",{format:"jpeg",quality:78,clip:{x:0,y:0,width,height:812,scale:width > 800 ? .42 : .7}});
                writeFileSync(join(process.env.PUBLIC_SCREENSHOTS,width+path.replaceAll("/","-")+".jpg"),Buffer.from(shot.data,"base64"),{flag:"wx"});
            }
            assert.ok(await js('!document.querySelector(".quick-links") && !!document.querySelector(".brand-logo-link") && !!document.querySelector(".nav-drawer-links")'));
        }
        async function inspectSection(selector,label,width){
            await js('document.querySelector("'+selector+'").scrollIntoView({block:"center",behavior:"instant"})');
            await delay(550);
            assert.ok(await js('document.querySelector("'+selector+'").scrollWidth<=document.querySelector("'+selector+'").clientWidth+1'),label);
            if (!process.env.PUBLIC_SCREENSHOTS) return;
            const shot=await call("Page.captureScreenshot",{format:"jpeg",quality:85});
            writeFileSync(join(process.env.PUBLIC_SCREENSHOTS,width+"-"+label+".jpg"),Buffer.from(shot.data,"base64"),{flag:"wx"});
        }
        for(const width of [1366,375]){
            await call("Emulation.setDeviceMetricsOverride",{width,height:812,mobile:width<500,deviceScaleFactor:1});
            await publicPage("/login");
            assert.ok(await js(`(()=>{
                document.querySelector('[data-tab="register"]').click();
                const form=document.querySelector('#register-form');
                const field=form.querySelector('[name="phone"]');
                field.value="+355 69 000 0000";
                const phones=new FormData(form).getAll("phone");
                return field.offsetWidth>0 && field.getBoundingClientRect().right<=innerWidth &&
                    phones.length===1 && phones[0]===field.value && form.querySelectorAll('input[type="tel"]').length===1;
            })()`),"Single registration phone at "+width);
            await publicPage("/");
            assert.ok(await js('getComputedStyle(document.querySelector(".showcase-dot"),"::before").height==="2px"'));
            assert.equal(await js('document.querySelectorAll(".quick-links").length'),0);
            const plan=await js('document.querySelector(".plan").textContent');
            for(const term of ['Test rules','13:00','09:00','Test street','info@example.test','555','Check dates and prices'])assert.ok(plan.includes(term));
            const story=await js('document.querySelector(".story").textContent');
            for(const phrase of ["timeless stone heritage","Kalaja","Obelisk","Ottoman bazaar","warm parquet floors","Full soundproofing","fresh-baked pastries","stone-baked pizza","24-hour security","shuttle transfers"]) assert.ok(story.includes(phrase),phrase);
            assert.ok(await js('document.querySelector(".hotel-content").nextElementSibling.id==="directions"'));
            await js('document.querySelector("#nav-drawer-toggle").click()');
            await waitFor(()=>js('document.querySelector("#nav-drawer").classList.contains("is-open")'));
            await js('document.querySelector("#nav-drawer-close").click();document.querySelector("#showcase-next").click()');
            assert.equal(await js('document.querySelector(".showcase-slide.is-active").dataset.slide'),"1");
            await js('document.querySelector("#showcase-prev").click();window.scrollTo({top:420,behavior:"instant"})');
            await waitFor(()=>js('document.querySelector(".hotel-showcase").getBoundingClientRect().width<innerWidth*.98'));
            await call('Emulation.setEmulatedMedia',{features:[{name:"prefers-reduced-motion",value:"reduce"}]});
            await waitFor(()=>js('getComputedStyle(document.querySelector(".hotel-showcase")).transform==="none"'));
            await call('Emulation.setEmulatedMedia',{features:[]});
            await inspectSection(".plan","plan",width);
            await publicPage("/rooms/"+slug);
            await js('document.querySelector("#room-slide-next").click()');
            await waitFor(()=>js('document.querySelector("#room-slide-counter").textContent.startsWith("2 /")'));
            await js('document.querySelectorAll(".js-open-lightbox")[1].click();document.querySelector("#lightbox-next").click()');
            assert.equal(await js('document.querySelector("#photo-lightbox").hidden'),false);
            await js('document.querySelector("#photo-lightbox-close").click();document.querySelector(".js-open-booking").click()');
            await waitFor(()=>js('!!document.querySelector("#booking-cal-grid button:enabled")'));
            assert.ok(await js('!document.querySelector("#summary-total").textContent.includes("€") && document.querySelector("#booking-submit-btn").disabled'));
            await js('document.querySelector("#cal-next-month").click();document.querySelector("#booking-cal-grid button:enabled").click();document.querySelectorAll("#booking-cal-grid button:enabled")[1].click()');
            assert.equal(await js('document.querySelector("#booking-guests").value'),"");
            assert.ok(await js('!document.querySelector("#summary-total").textContent.includes("€")'));
            const selectGuests=n=>js('document.querySelector("#booking-guests").value="'+n+'";document.querySelector("#booking-guests").dispatchEvent(new Event("change"))');
            await selectGuests(1);
            await waitFor(()=>js('document.querySelector("#summary-total").textContent.includes("€45.00")'));
            await selectGuests(2);
            await waitFor(()=>js('document.querySelector("#summary-total").textContent.includes("€60.00")'));
            await js('document.querySelector("#booking-cal-grid button:enabled").click()');
            assert.ok(await js('document.querySelector("#booking-submit-btn").disabled'));
            await js('document.querySelectorAll("#booking-cal-grid button:enabled")[3].click()');
            await waitFor(()=>js('document.querySelector("#summary-total").textContent.includes("€180.00") && document.querySelector("#summary-nightly").textContent==="€60.00"'));
            await inspectSection(".booking-summary-bar","price",width);
            assert.equal(await js('document.querySelector("#review-price").textContent'),"Stay total · €180.00");
            await publicPage("/rooms");
            assert.ok(await js('[...document.querySelectorAll(".room-card")].every(card=>!card.textContent.includes("€"))'));
            await js('document.querySelector(".js-open-amenities").click()');
            assert.equal(await js('document.querySelector("#amenities-modal").hidden'),false);
            for(const guide of ["old-bazaar","gjirokaster-castle","zekate-house","tepelene"]){
                await publicPage("/city/"+guide);
                assert.ok(await js('document.querySelector(".guide-photo img").naturalWidth>0'));
                assert.ok(await js(`JSON.parse(document.querySelector('script[type="application/ld+json"]').textContent).name===document.querySelector("h1").textContent && document.querySelector('meta[name=description]').content.length>20 && document.querySelector(".hero-actions a").pathname==="/rooms"`),guide);
            }
            console.log("Public pages passed at",width);
        }
        await call("Emulation.clearDeviceMetricsOverride");
        await call('Browser.grantPermissions',{origin:base,permissions:['geolocation']});
        await call('Emulation.setGeolocationOverride',{latitude:40.0743,longitude:20.1381,accuracy:15});
        await call('Page.navigate',{url:base+'/city'});
        await waitFor(()=>js('document.querySelector("#travel-toggle") && document.readyState==="complete"'));
        await js('document.querySelector("#travel-toggle").click()');
        await waitFor(()=>js('document.querySelector("#travel-tips").textContent.includes("Test Lodge")'));
        await js('document.querySelector("#travel-toggle").click()');
        assert.equal(await js('document.querySelector("#travel-tips").textContent'),'');
        await call('Page.navigate',{url:base+'/rooms'});
        await waitFor(()=>js('document.querySelector(".js-open-booking") && document.readyState==="complete"'));
        await js('document.querySelector(".js-open-booking").click()');
        await waitFor(()=>js('document.querySelectorAll("#booking-cal-grid button:enabled").length>0'));
        await js('document.querySelector("#cal-next-month").click(); document.querySelector("#booking-cal-grid button:enabled").click();document.querySelectorAll("#booking-cal-grid button:enabled")[1].click()');
        assert.ok(await js('document.querySelector("#booking-check-out").value'));
        await js('document.querySelector("#booking-guests").value="2";document.querySelector("#booking-guests").dispatchEvent(new Event("change"))');
        await waitFor(()=>js('!document.querySelector("#booking-submit-btn").disabled'));
        const quoted=await js('document.querySelector("#summary-total").textContent.split(" · ")[0]');
        await js(`document.querySelector("#booking-guest-name").value="Browser Test";
            document.querySelector("#booking-guest-email").value="browser@example.test";
            document.querySelector("#booking-guest-phone").value="12345";
            document.querySelector("#booking-submit-btn").click()`);
        await waitFor(()=>js('document.querySelector("#auth-verify-modal").hidden===false'));
        await js('document.querySelector("#auth-verify-subtitle + button").click()');
        assert.equal(await js('document.querySelector("#auth-confirm-pass-wrap").hidden'),true);
        await js('document.querySelector("#auth-verify-subtitle + button").click()');
        await js(`document.querySelector("#auth-verify-password").value=document.querySelector("#auth-verify-confirm-password").value="browser-password";
            document.querySelector("#auth-verify-submit").click()`);
        await waitFor(()=>js('location.pathname==="/verify" && document.readyState==="complete"'));
        assert.equal(recipients.shift(),"browser@example.test");
        const code=messages.at(-1);
        assert.ok(code);
        assert.ok(await js('document.querySelectorAll("input").length===1 && document.querySelector("#resend").disabled && document.querySelector("#code").autocomplete==="one-time-code"'));
        await js('document.querySelector("#code").value='+JSON.stringify(code)+';document.querySelector("#verify button").click()');
        await waitFor(()=>js('location.pathname.startsWith("/ticket/") && document.readyState==="complete"'));
        assert.ok(await js('document.body.innerText.toLowerCase().includes("pending")'));
        assert.ok(await js("document.body.innerText.includes("+JSON.stringify(quoted+" total")+")"));
        const guestID=Number(sql("SELECT b.id FROM bookings b JOIN users u ON b.user_id=u.id WHERE u.email='browser@example.test'"));
        await call('Page.navigate',{url:base+'/my-stay'});
        await waitFor(()=>js('!!document.querySelector("#reservation-'+guestID+' .status-pending")'));
        await js("window.guestPanel=true");
        await request('/host/bookings/'+guestID+'/accept',303,new URLSearchParams(),host);
        await waitFor(()=>js('window.guestPanel && !!document.querySelector("#reservation-'+guestID+' .status-accepted")'));
        for(const width of [1366,375]){
            await call('Emulation.setDeviceMetricsOverride',{width,height:820,deviceScaleFactor:1,mobile:width<500});
            assert.ok(await js('document.documentElement.scrollWidth<=innerWidth+1 && document.querySelector(".stay-actions button").getBoundingClientRect().right<=innerWidth'));
        }
        await js('window.confirm=()=>true;document.querySelector(".stay-actions button").click()');
        await waitFor(()=>js('window.guestPanel && !!document.querySelector("#reservation-'+guestID+' .status-cancelled")'));
        assert.equal(sql("SELECT count(*) FROM booking_events WHERE booking_id="+guestID+" AND status='cancelled'"),'1');
        console.log("Customer panel, ownership checks, mobile layout, live acceptance and cancellation passed");
        await call('Network.setCookie',{url:base,name:'kekezi_session',value:host.split('=')[1]});
        await call('Page.navigate',{url:base+'/host'});
        await waitFor(()=>js('document.querySelector("#open-pending-bookings-card") && document.readyState==="complete"'));
        await waitFor(()=>js('document.querySelector("#connection").textContent.includes("connected")'));
        await js('window.stillOpen=true;document.querySelector("#open-pending-bookings-card").click()');
        assert.ok(await js('document.querySelector("#host-list-body form[action$=\\"/accept\\"]") !== null'));
        await call("Browser.grantPermissions",{origin:base,permissions:["notifications"]});
        await call("ServiceWorker.enable");
        await waitFor(()=>registrationId);
        const mockPush=body=>call("ServiceWorker.deliverPushMessage",{origin:base,registrationId,data:JSON.stringify({url:"/host#stay-"+b.id,body,eventId:21})});
        const notices=()=>js('navigator.serviceWorker.ready.then(r=>r.getNotifications()).then(ns=>ns.map(n=>[n.body,n.data]))');
        await waitFor(()=>js('!document.querySelector("#device-status").textContent.includes("Checking")'));
        assert.ok(await js('!document.querySelector("#device-status").textContent.includes("registration confirmed")'));
        if(testVapid){
            // Simulate browser subscription material on this page only. No booking
            // is created until the synthetic endpoint has been removed.
            assert.ok(await js(`(async()=>{
                const reg=await navigator.serviceWorker.ready;
                const pair=await crypto.subtle.generateKey({name:"ECDH",namedCurve:"P-256"},true,["deriveBits"]);
                const encode=buf=>btoa(String.fromCharCode(...new Uint8Array(buf))).replaceAll("+","-").replaceAll("/","_").replace(/=+$/,"");
                const keys={p256dh:encode(await crypto.subtle.exportKey("raw",pair.publicKey)),auth:encode(crypto.getRandomValues(new Uint8Array(16)))};
                let local=null, failOnce=true;
                const original=window.fetch;
                window.fetch=(url,opts)=>{
                    if(failOnce && url==="/host/subscription"){
                        failOnce=false;
                        return Promise.resolve(new Response("",{status:503}));
                    }
                    return original(url,opts);
                };
                reg.pushManager.getSubscription=async()=>local;
                reg.pushManager.subscribe=async options=>local={
                    options,endpoint:"https://fcm.googleapis.com/fcm/send/isolated-browser-test",
                    keys,unsubscribe:async()=>{local=null;return true;}
                };
                window.restoreDevice=()=>{
                    window.fetch=original;
                    delete reg.pushManager.getSubscription;
                    delete reg.pushManager.subscribe;
                };
                return Notification.permission==="granted" && reg.scope===location.origin+"/";
            })()`));
            await js('document.querySelector("#subscribe").click()');
            await waitFor(()=>js('document.querySelector("#device-status").textContent.includes("503") && document.querySelector("#test-push").disabled'));
            assert.equal(sql("SELECT count(*) FROM push_subscriptions"),"0");
            await js('document.querySelector("#subscribe").click()');
            await waitFor(()=>js('document.querySelector("#device-status").textContent.includes("Server registration confirmed") && !document.querySelector("#test-push").disabled'));
            assert.equal(sql("SELECT count(*) FROM push_subscriptions s JOIN users u ON u.id=s.user_id WHERE u.role='host'"),"1");
            await js('document.querySelector("#subscribe").click()');
            await waitFor(()=>js('document.querySelector("#device-status").textContent.includes("disabled on this device")'));
            assert.equal(sql("SELECT count(*) FROM push_subscriptions"),"0");
            await js("restoreDevice()");
            console.log("Simulated PushManager, failed registration, PostgreSQL host persistence and unsubscribe passed");
        }
        await mockPush("First delivery");
        await waitFor(async()=>(await notices()).length===1);
        await waitFor(()=>js('document.querySelector("#delivery-status").textContent.includes("confirmed notification display")'));
        await mockPush("Duplicate");
        await waitFor(()=>js('document.querySelector("#delivery-status").textContent.includes("suppressed")'));
        assert.deepEqual(await notices(),[["First delivery","/host#stay-"+b.id]]);
        await js("navigator.serviceWorker.ready.then(r=>r.getNotifications()).then(ns=>ns.forEach(n=>n.close()))");
        console.log("Edge simulated service worker push notification, deep link target and duplicate suppression passed");
        const count=()=>js('parseInt(document.querySelector("#pending-bookings-count-label").textContent)');
        const before=await count();
        // Open a second host tab on the calendar and leave the first popup open.
        const other=await call("Target.createTarget",{url:base+"/host#calendar",background:true});
        const tabs=await (await fetch('http://127.0.0.1:'+debugPort+'/json/list')).json();
        const peer=new WebSocket(tabs.find(t=>t.id===other.targetId).webSocketDebuggerUrl);
        await new Promise(resolve=>peer.onopen=resolve);
        let peerId=0;
        const peerJS=expression=>new Promise((resolve,reject)=>{
            const n=++peerId;
            const guard=setTimeout(()=>reject(Error("Second host tab timeout")),5000);
            peer.onmessage=({data})=>{
                const msg=JSON.parse(data);
                if(msg.id!==n)return;
                clearTimeout(guard);
                resolve(msg.result?.result?.value);
            };
            peer.send(JSON.stringify({method:"Runtime.evaluate",id:n,params:{expression,returnByValue:true}}));
        });
        await waitFor(()=>peerJS('document.querySelector("#connection").textContent.includes("connected")'));
        const roomId=Number(sql("SELECT id FROM rooms WHERE slug='standard-double-room'"));
        const start=await peerJS(`(()=>{
            const unit=document.querySelector("#unit");
            unit.value="${roomId}";
            unit.dispatchEvent(new Event("change"));
            document.querySelector("#next").click();
            window.sameCalendar=true;
            return document.querySelectorAll("#month-days button")[19].getAttribute("aria-label").split(" ")[0];
        })()`);
        assert.ok(start);
        const end=start.slice(0,8)+"22";
        const calendarState=state=>peerJS(`window.sameCalendar && document.querySelectorAll("#month-days button")[19].getAttribute("aria-label").startsWith("${start} ${state}")`);
        assert.ok(await calendarState("available"));
        const live=await (await book(start,end,201)).json();
        await waitFor(()=>calendarState("pending"));
        const action="/host/bookings/"+live.id+"/accept";
        await waitFor(async()=>await count()===before+1);
        assert.ok(await js(`!!document.querySelector('#host-list-body form[action="${action}"]')`));
        await js(`document.querySelector('#host-list-body form[action="${action}"] button').click()`);
        await waitFor(async()=>await count()===before);
        const state=(id,status)=>js(`!!document.querySelector('#stay-${id} .pill.${status}') && window.stillOpen`);
        await waitFor(()=>state(live.id,"accepted"));
        await waitFor(()=>calendarState("accepted"));
        await js('document.querySelector("#host-list-close").click()');
        await js('location.hash="stay-'+live.id+'"');
        await waitFor(()=>js('document.querySelector("#stay-'+live.id+'").open'));
        await request('/my-stay/'+live.id+'/cancel',303,new URLSearchParams({status:"confirmed"}),guest);
        await waitFor(()=>state(live.id,"cancelled"));
        await waitFor(()=>calendarState("available"));
        await call("Network.emulateNetworkConditions",{offline:true,latency:0,downloadThroughput:-1,uploadThroughput:-1});
        await delay(500);
        const missed=await (await book(start,end,201)).json();
        await waitFor(()=>calendarState("pending"));
        await call("Network.emulateNetworkConditions",{offline:false,latency:0,downloadThroughput:-1,uploadThroughput:-1});
        await waitFor(()=>state(missed.id,"pending"));
        await request('/host/bookings/'+missed.id+'/decline',303,new URLSearchParams(),host);
        await waitFor(()=>state(missed.id,"declined"));
        await waitFor(()=>calendarState("available"));
        assert.equal(await peerJS("document.querySelectorAll('#stay-"+missed.id+"').length"),1);
        peer.close();
        await call("Target.closeTarget",{targetId:other.targetId});
        console.log("Two open dashboards stayed synchronized through the calendar lifecycle");
        await waitFor(()=>statusMail.some(m=>m.id===missed.id&&m.status==="declined"));
        assert.match(await (await request(missed.ticket_url,200,null,guest)).text(),/status-declined/);
        assert.equal(await js('document.querySelectorAll("#stay-'+missed.id+'").length'),1);
        console.log("Live pending list, decision, cancellation, reconnect, decline and customer mail passed");
        await call('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
        const fits=async label=>{
            const width=await js('document.documentElement.scrollWidth');
            assert.ok(width<=391,label+' width '+width+' '+await js('[...document.querySelectorAll("main *")].filter(e=>e.getBoundingClientRect().right>392).slice(0,5).map(e=>e.className).join(",")'));
        };
        for(const tab of ['today','stays','calendar','rooms','settings']){
            await js('location.hash="'+tab+'"');
            await waitFor(()=>js('document.querySelector("[data-panel='+tab+']").hidden===false'));
            await fits(tab);
        }
        const visit=async path=>{
            await call('Page.navigate',{url:base+path});
            await waitFor(()=>js('location.pathname==="'+path+'" && document.readyState==="complete"'));
            await fits(path);
        };
        console.log("Verified signup through pending ticket and host tabs");
        await js(`location.hash="calendar";document.querySelector("#next").click();`);
        await waitFor(()=>js('document.querySelector("[data-panel=calendar]").hidden===false'));
        await js(`const block=document.querySelector(".block-form");block.elements.start_date.value=block.elements.end_date.value="2098-11-08";block.requestSubmit()`);
        await waitFor(()=>js('document.querySelector("form[action^=\\"/host/blocks/\\"]")!==null && window.stillOpen && document.querySelector("#notice").textContent.includes("saved")'));
        await fits("saved block");
        await visit('/host/rooms/'+slug+'/edit');
        await js(`(async()=>{const f=document.querySelector('#upload input[type=file]'),dt=new DataTransfer();
            dt.items.add(new File([await (await fetch('/static/images/kekezi-192.png')).blob()],'camera.png',{type:'image/png'}));
            f.files=dt.files;f.dispatchEvent(new Event('change',{bubbles:true}));})()`);
        await waitFor(()=>js('!!document.querySelector("#preview img")'));
        await fits('preview');
        await js('document.querySelector("#upload button").click()');
        await waitFor(()=>js('!!document.querySelector("#photos img[src^=\\"/api/room-images/\\"]")'));
        await fits("saved photo");
        for(const path of ['/rooms','/city','/']) await visit(path);
        await waitFor(()=>js('!!navigator.serviceWorker.controller'));
        await call('Network.enable');
        server.kill();
        await waitFor(()=>server.exitCode!==null||server.signalCode!==null);
        assert.equal(await js('fetch("/host/settings",{method:"POST"}).then(r=>r.ok,()=>false)'),false);
        await call('Page.navigate',{url:base+'/host'});
        await waitFor(()=>js('document.title.includes("Connection lost")'));
        console.log('Mobile management, photo preview, public layouts and offline fallback passed');
        console.log('Browser location opt-in, stop, guest calendar and pending host panel passed');
        socket.send(JSON.stringify({method:'Browser.close',id:++id}));
        await delay(750);
    }
} finally {
    smtp.close();socket?.close();
    browser?.kill();
    server?.kill();
    if(container)run('docker','stop','-t','2',container);
    rmSync(tmp,{recursive:true,force:true,maxRetries:5});
}
