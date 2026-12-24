"""Normal end-to-end first-party exchange with a disposable folder; no credentials printed."""
import hashlib, http.client, json, os, re, signal, ssl, subprocess, sys, tempfile
from pathlib import Path
from urllib.parse import parse_qs, urlencode, urlsplit

exe = str(Path(sys.argv[1]).resolve())
with tempfile.TemporaryDirectory(prefix='homecloud-e2e-') as td:
    home = Path(td)/'home'; home.mkdir()
    folder = Path(td)/'shared'; folder.mkdir()
    p = subprocess.Popen([exe], cwd=td, env={**os.environ,'HOME':str(home)}, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
    try:
        # Panel prints both local URL and local access code before serving.
        head=''.join(p.stdout.readline() for _ in range(5))
        base=re.search(r'http://127[.]0[.]0[.]1:\d+/',head).group(0)
        code=re.search(r'(?<![A-Z2-7])[A-Z2-7]{5}-[A-Z2-7]{5}(?![A-Z2-7])',head).group(0)
        endpoint=urlsplit(base); control_key=''
        def panel(method,data):
            c=http.client.HTTPConnection(endpoint.hostname,endpoint.port,timeout=8)
            c.request('POST','/control/'+method,json.dumps(data),{'Content-Type':'application/json','Origin':base.rstrip('/'),'X-Panel-Key':control_key})
            r=c.getresponse(); payload=r.read(); c.close()
            if method=='options' and r.status==503:
                print('SKIP: local panel and unlock passed; this environment does not permit listing physical network interfaces.'); sys.exit(77)
            assert r.status==200, (method,r.status); return json.loads(payload)
        control_key=panel('unlock',{'code':code})['session']
        nets=panel('options',{})['networks']; assert nets, 'No private IPv4 interface for synthetic LAN test'
        lease=panel('start',{'ip':nets[0]['ip'],'folder':str(folder),'hours':1})
        assert lease['active']
        q=parse_qs(urlsplit(lease['pair']).query); u=urlsplit(q['url'][0])
        # Retrieve the certificate before sending any authentication and trust only the exact pinned DER.
        probe=ssl.get_server_certificate((u.hostname,u.port)); der=ssl.PEM_cert_to_DER_cert(probe)
        assert hashlib.sha256(der).hexdigest()==q['pin'][0]
        ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT); ctx.load_verify_locations(cadata=probe)
        def data(method,path,body=None):
            c=http.client.HTTPSConnection(u.hostname,u.port,timeout=8,context=ctx)
            c.request(method,path,body,{'Authorization':'Bearer '+q['token'][0],'Content-Type':'application/octet-stream'})
            r=c.getresponse(); payload=r.read(); c.close(); assert r.status in (200,201), (path.split('?')[0],r.status); return payload
        inf=json.loads(data('GET','/api/info')); assert inf['root']==folder.name
        sample='Тетрадь 01.bin'; sub='Занятия'; content=bytes(range(256))*257
        data('POST','/api/mkdir?'+urlencode({'dir':'','name':sub}),b'')
        data('POST','/api/upload?'+urlencode({'dir':sub,'name':sample}),content)
        listing=json.loads(data('GET','/api/list?'+urlencode({'path':sub})))
        assert any(e['name']==sample and e['size']==len(content) for e in listing['entries'])
        assert data('GET','/api/download?'+urlencode({'path':sub+'/'+sample}))==content
        assert (folder/sub/sample).read_bytes()==content
        assert not panel('stop',{})['active']
        print('PASS: real Linux app launch, local panel, selected folder, pairing, pinned HTTPS, folder, upload, list, byte-matching download, stop.')
    finally:
        p.send_signal(signal.SIGINT)
        try: p.wait(timeout=3)
        except subprocess.TimeoutExpired: p.kill(); p.wait()
