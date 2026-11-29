// Live signals never carry private content. Existing authenticated APIs remain
// the source of truth and polling remains active if this channel is unavailable.
export function startLiveUpdates(token, onUpdate) {
 const controller=new AbortController();
 let updateTimer=null;
 const scheduleUpdate=()=>{if(updateTimer!==null)return;updateTimer=setTimeout(()=>{updateTimer=null;if(!controller.signal.aborted)onUpdate()},200)};
 const wait=ms=>new Promise(resolve=>{const finish=()=>{clearTimeout(timer);controller.signal.removeEventListener('abort',finish);resolve()};const timer=setTimeout(finish,ms);controller.signal.addEventListener('abort',finish,{once:true});if(controller.signal.aborted)finish()});
 async function run(){
  while(!controller.signal.aborted){
   let delay=15000;
   try{
    const headers={Authorization:'Bearer '+token};
    const cap=await fetch('/api/live-updates/capability',{headers,signal:controller.signal});
    if(cap.status===401)return;
    const data=cap.ok?await cap.json():null;
    if(data?.enabled){
     const opened=Date.now();
     const response=await fetch('/api/live-updates',{headers,signal:controller.signal});
     if(response.status===401)return;
     if(response.ok&&response.body){
      const reader=response.body.getReader(),decoder=new TextDecoder();let pending='';
      while(!controller.signal.aborted){const {done,value}=await reader.read();if(done)break;pending+=decoder.decode(value,{stream:true}).replace(/\r\n/g,'\n');if(pending.length>65536)throw new Error('Invalid live event');let end;while((end=pending.indexOf('\n\n'))>=0){const event=pending.slice(0,end);pending=pending.slice(end+2);if(event.split('\n').includes('event: update'))scheduleUpdate()}}
      // A proxy that immediately closes streams must not cause a retry storm.
      delay=Date.now()-opened<5000?15000:250;
     }
    }
   }catch(error){if(controller.signal.aborted)return}
   await wait(delay);
  }
 }
 run();
 return ()=>{controller.abort();if(updateTimer!==null)clearTimeout(updateTimer)};
}
