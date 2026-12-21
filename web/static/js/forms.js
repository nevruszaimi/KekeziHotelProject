document.addEventListener("submit",async event=>{
    const form=event.target;
    if(!form.action.startsWith(location.origin+"/host/"))return;
    event.preventDefault();
    const submitter=event.submitter;
    if(form.dataset.sending)return;
    const action=form.action;
    if((/\/(decline|delete|cancel)$/.test(action)||submitter?.value==="remove")&&
        form.id!=="host-cancel-final-form"&&!confirm("Confirm this change? It cannot be undone."))return;
    const data=new FormData(form,submitter);
    const message=document.createElement("p");
    message.setAttribute("role","alert");
    form.querySelector(".result")?.remove();
    message.className="result";
    form.append(message);
    message.textContent="Saving…";
    form.dataset.sending="yes";
    if(submitter)submitter.disabled=true;
    try{
        const res=await fetch(action,{method:"POST",body:form.enctype==="multipart/form-data"?data:new URLSearchParams(data)});
        if(!res.ok) throw new Error(res.status===503?"Connection lost. Check the current status before retrying.":(await res.text()).slice(0,200));
        if(!res.redirected||!new URL(res.url).pathname.startsWith("/host"))throw new Error("Sign in again to confirm this change.");
        if(document.getElementById("desk") && /^\/host\/(bookings|blocks)(\/|$)/.test(new URL(action).pathname)){
            document.getElementById("notice").textContent="Changes saved.";
            document.dispatchEvent(new Event("inventory-saved"));
            message.remove();
            delete form.dataset.sending;
            if(submitter)submitter.disabled=false;
            return;
        }
        const target=new URL(res.url);
        if(!target.hash)target.hash=location.hash;
        target.searchParams.set("saved","1");
        location.replace(target);
        if(target.pathname+target.search===location.pathname+location.search)location.reload();
    }catch(error){
        message.textContent=error.message+" Check the latest status before trying again.";
        delete form.dataset.sending;
        if(submitter)submitter.disabled=false;
    }
});
