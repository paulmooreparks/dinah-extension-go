const {test}=require('node:test'),assert=require('node:assert/strict'),vm=require('node:vm'),fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto');
function fixture({setTimer=setTimeout,clearTimer=clearTimeout}={}){
 const handlers={},posted=[],documentHandlers={},document={activeElement:null,documentElement:{dataset:{},style:{setProperty(){}}},addEventListener(name,fn){documentHandlers[name]=fn;},querySelectorAll(){return this.fallbacks||[];}};
 const control=(name,options={})=>({name,isConnected:true,tabIndex:0,disabled:false,...options,matches(){return this.disabled;},closest(){return this.inert?{}:null;},getClientRects(){return this.hidden?[]:[{}];},hasAttribute(){return false;},focus(){if(!this.disabled&&!this.hidden&&!this.inert)document.activeElement=this;}});
 document.body=control('body');const parent={},window={addEventListener(name,fn){handlers[name]=fn;}};
 const port={postMessage(value){posted.push(value);},start(){},close(){this.closed=true;}};
 vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../web/dinah-extension.js'),'utf8'),{window,document,parent,crypto:crypto.webcrypto,console,setTimeout:setTimer,clearTimeout:clearTimer,getComputedStyle:n=>({visibility:n.hidden?'hidden':'visible'})});
 handlers.message({source:parent,data:{type:'dinah-extension-init',version:1,appearance:{mode:'light',tokens:{}},workspace:{},shared:{selection:{file:'a.txt'}}},ports:[port]});
 const emit=(event,data)=>port.onmessage({data:{version:1,event,data}});
 async function excursion(target,result={focused:true}){document.activeElement=target;const promise=window.dinah.hostCommand('focus-menubar');await Promise.resolve();await Promise.resolve();const request=posted.at(-1);port.onmessage({data:{version:1,reply:request.id,...(result.error?{error:result.error}:{result})}});try{await promise;}catch{}return request.focusToken;}
 async function answer(promise,result){await Promise.resolve();await Promise.resolve();const request=posted.at(-1);port.onmessage({data:{version:1,reply:request.id,result}});await promise;return request;}
 return{document,control,emit,excursion,answer,window,posted,port,hide:handlers.pagehide,focus(target){document.activeElement=target;documentHandlers.focusin({target});}};
}
test('stale focus return retains a newer excursion',async()=>{const f=fixture(),first=f.control('first'),second=f.control('second'),other=f.control('other');const old=await f.excursion(first),current=await f.excursion(second);f.document.activeElement=other;f.emit('focus-return',{token:old});assert.equal(f.document.activeElement,other);f.emit('focus-return',{token:current});assert.equal(f.document.activeElement,second);});
test('failed or rejected menubar entry disarms its return token',async()=>{for(const result of [{focused:false},{error:'unavailable'}]){const f=fixture(),input=f.control('input'),other=f.control('other'),token=await f.excursion(input,result);f.document.activeElement=other;f.emit('focus-return',{token});assert.equal(f.document.activeElement,other);}});
test('restoration skips disabled, removed, hidden and inert controls',async()=>{for(const property of ['disabled','hidden','inert','removed']){const f=fixture(),input=f.control('input'),hidden=f.control('hidden',{hidden:true}),main=f.control('main');f.document.fallbacks=[hidden,main];const token=await f.excursion(input);if(property==='removed')input.isConnected=false;else input[property]=true;f.document.activeElement=f.document.body;f.emit('focus-return',{token});assert.equal(f.document.activeElement,main);}});

test('shared state starts from the init message, follows shared events and sends set() to the host',async()=>{const f=fixture(),dinah=f.window.dinah,seen=[];dinah.on('shared',change=>seen.push(change));const json=value=>JSON.stringify(value);assert.equal(json(dinah.shared.get()),json({selection:{file:'a.txt'}}));f.emit('shared',{key:'branch',value:'main',from:'pane'});assert.equal(dinah.shared.get().branch,'main');assert.equal(json(seen),json([{key:'branch',value:'main',from:'pane'}]));const request=await f.answer(dinah.shared.set('selection',{file:'b.txt'}),{updated:true});assert.equal(request.method,'shared-set');assert.equal(json(request.value),json({file:'b.txt'}));assert.equal(dinah.shared.get().selection.file,'b.txt');await f.answer(dinah.shared.set('branch'),{updated:true});assert.equal('branch' in dinah.shared.get(),false);f.emit('shared',{key:'selection',value:null,from:'pane'});assert.equal('selection' in dinah.shared.get(),false);});
test('hostCommand passes its payload through',async()=>{const f=fixture();const request=await f.answer(f.window.dinah.hostCommand('open-diff',{key:'k',title:'t'}),{opened:true});assert.equal(request.method,'host-command');assert.equal(request.command,'open-diff');assert.equal(JSON.stringify(request.payload),JSON.stringify({key:'k',title:'t'}));const plain=await f.answer(f.window.dinah.hostCommand('keyboard-shortcuts'),{ran:true});assert.equal(plain.payload,undefined);});

test('openedFile reads the state Dinah gives a view that opens a file, and nothing else',()=>{const f=fixture(),dinah=f.window.dinah;const file={path:'C:\\work\\change.diff',mediaType:'text/x-diff',resource:{workspaceId:'ws',sourceId:'main',path:'change.diff'},line:12};assert.equal(JSON.stringify(dinah.openedFile(JSON.stringify({open:file}))),JSON.stringify(file));for(const other of ['','branch=main','{"open":{}}','{"view":"log"}','{not json',undefined,'{"open":'+JSON.stringify(file)+'}'+' '.repeat(8192)])assert.equal(dinah.openedFile(other),null);});

test('host-prepared native excursion restores the last child control and rejects stale tokens',()=>{const f=fixture(),first=f.control('first'),second=f.control('second');f.focus(first);f.document.activeElement=f.document.body;f.emit('focus-prepare',{token:'native-excursion-first'});f.focus(second);f.emit('focus-prepare',{token:'native-excursion-second'});f.document.activeElement=f.document.body;f.emit('focus-return',{token:'native-excursion-first'});assert.equal(f.document.activeElement,f.document.body);f.emit('focus-return',{token:'native-excursion-second'});assert.equal(f.document.activeElement,second);});

test('an action keeps its original correlation past the control timeout', async () => {
 const timers = new Map();
 const f = fixture({
  setTimer(callback, delay) {
   const token = Symbol();
   timers.set(token, {callback, delay});
   return token;
  },
  clearTimer(token) { timers.delete(token); }
 });
 const {dinah} = f.window;
 const action = dinah.call('advance');
 const control = dinah.commands([]);
 const actionResult = action.then(value => ({value}), error => ({error: error.message}));
 const controlRejected = assert.rejects(control, /host did not respond/);
 await Promise.resolve();
 const requests = f.posted.slice(1);
 assert.deepEqual(requests.map(request => request.method), ['call', 'commands']);
 for (const [token, timer] of timers) {
  assert.equal(timer.delay, 120000);
  timers.delete(token);
  timer.callback();
 }
 await controlRejected;
 f.port.onmessage({data: {version: 1, reply: requests[0].id, result: 'committed once'}});
 assert.deepEqual(await actionResult, {value: 'committed once'});
 assert.equal(f.posted.length, 3);
});

test('the host error settles the action with its original reply ID', async () => {
 const f = fixture();
 const action = f.window.dinah.call('advance');
 const rejected = assert.rejects(action, /action deadline exceeded/);
 await Promise.resolve();
 f.port.onmessage({data: {version: 1, reply: f.posted.at(-1).id, error: 'action deadline exceeded'}});
 await rejected;
});

test('retiring the frame or host connection settles pending requests and prevents new posts', async () => {
 for (const close of [f => f.hide(), f => f.emit('bridge-closed')]) {
  const f = fixture();
  const {dinah} = f.window;
  const action = assert.rejects(dinah.call('advance'), /closed/);
  const control = assert.rejects(dinah.commands([]), /closed/);
  await Promise.resolve();
  close(f);
  assert.equal(f.port.closed, true);
  await Promise.all([action, control]);
  await assert.rejects(dinah.call('advance'), /closed/);
  assert.equal(f.posted.length, 3);
 }
});
