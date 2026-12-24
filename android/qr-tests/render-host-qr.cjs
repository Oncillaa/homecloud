/* Recreates the on-PC QR from the actual bundled QR painter, no network/real secrets. */
const fs = require('fs'), vm = require('vm'), path=require('path');
const qrPath=path.join(__dirname,'../../host/control/qr.js');
const window={};
vm.runInNewContext(fs.readFileSync(qrPath,'utf8'),{window});
const canvas={
 getContext() {
   const width=this.width,height=this.height, pixels=this.pixels=Buffer.alloc(width*height);
   return {
     fillStyle:'#fff',
     fillRect(x,y,w,h){ const color=this.fillStyle==='#fff'?255:23;
        for(let i=0;i<h;i++)pixels.fill(color,(y+i)*width+x,(y+i)*width+x+w); }
   }
 }
};
const pair='homecloud://pair?v=1&url=https%3A%2F%2F192.168.10.11%3A8777&token='+'A'.repeat(43)+'&pin='+'ab'.repeat(32);
window.drawLocalQR(canvas,pair);
fs.writeFileSync(process.argv[2],canvas.pixels);
