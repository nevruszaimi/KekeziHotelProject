const form=document.querySelector("#upload");
let files=[], generation=0;
const message=document.getElementById("photo-message");
const preview=document.getElementById("preview");
const send=form.querySelector("button");
form.addEventListener("change",async event=>{
    const current=++generation;
    files=[];
    preview.replaceChildren();
    send.disabled=true;
    message.textContent="Preparing previews…";
    try {
        const chosen=[...event.target.files];
        if(!chosen.length||chosen.length>8)throw Error();
        const prepared=[];
        for(const file of chosen){
            if(file.size>24000000)throw Error();
            const photo=await createImageBitmap(file);
            const canvas=document.createElement("canvas");
            const scale=Math.min(1,1920/Math.max(photo.width,photo.height));
            canvas.width=Math.max(1,Math.round(photo.width*scale));
            canvas.height=Math.max(1,Math.round(photo.height*scale));
            const ctx=canvas.getContext("2d");
            ctx.fillStyle="#fff";
            ctx.fillRect(0,0,canvas.width,canvas.height);
            ctx.drawImage(photo,0,0,canvas.width,canvas.height);
            photo.close();
            const blob=await new Promise(resolve=>canvas.toBlob(resolve,"image/jpeg",0.88));
            if(current!==generation)return;
            if(!blob||blob.size>8*1024*1024)throw Error();
            prepared.push(blob);
            const img=new Image();
            img.alt="Preview "+prepared.length;
            img.onload=()=>URL.revokeObjectURL(img.src);
            img.src=URL.createObjectURL(blob);
            preview.append(img);
        }
        if(prepared.reduce((sum,b)=>sum+b.size,0)>19*1024*1024)throw Error();
        files=prepared;
        send.disabled=false;
        message.textContent=files.length+" ready. Review before uploading.";
    } catch {
        if(current!==generation)return;
        preview.replaceChildren();
        message.textContent="Choose up to eight smaller photos in a supported format.";
    }
});
form.addEventListener("formdata",event=>{
    event.formData.delete("images");
    event.formData.delete("camera");
    for(const blob of files)event.formData.append("images",blob,"photo.jpg");
});
const capacity=document.querySelector("[name=capacity]");
const grid=document.querySelector(".edit-rates-grid");
capacity.oninput=()=>{
    if(!capacity.validity.valid)return;
    while(grid.children.length<Number(capacity.value)){
        const row=grid.children[0].cloneNode(true);
        const n=grid.children.length+1;
        row.querySelector("input").name="rate_"+n;
        row.querySelector("span").textContent=n+" Guests";
        grid.append(row);
    }
    [...grid.children].forEach((row,i)=>{
        row.hidden=i>=Number(capacity.value);
        row.querySelector("input").disabled=row.hidden;
    });
};
