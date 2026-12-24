// Synthetic, loopback-only server for the JVM transport integration tests; not an app service.
package main
import (
  "crypto/ecdsa"; "crypto/elliptic"; "crypto/rand"; "crypto/sha256"; "crypto/tls"; "crypto/x509"; "crypto/x509/pkix";
  "encoding/hex"; "encoding/json"; "fmt"; "io"; "math/big"; "net"; "net/http"; "net/http/httptest"; "os"; "strings"; "sync"; "time"
)
func main(){
  key,_:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader)
  crt:= &x509.Certificate{SerialNumber:big.NewInt(2), Subject:pkix.Name{CommonName:"fixture"},NotBefore:time.Now().Add(-time.Hour), NotAfter:time.Now().Add(time.Hour),KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},IPAddresses:[]net.IP{net.ParseIP("127.0.0.1"),net.ParseIP("192.168.53.11")}}
  der,e:=x509.CreateCertificate(rand.Reader,crt,crt,&key.PublicKey,key);if e!=nil{panic(e)}
  var uploads=map[string][]byte{}; var mu sync.Mutex
  var s *httptest.Server
  s=httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
    if r.Header.Get("Authorization")!="Bearer "+strings.Repeat("A",43){http.Error(w,"no",401);return}
    switch r.URL.Path {
      case "/api/info": io.WriteString(w,`{"name":"PC","free_bytes":2,"max_upload":2147483648,"root":"Shared"}`)
      case "/api/list":
         if r.URL.Query().Get("path")=="redirect"{http.Redirect(w,r,s.URL+"/trap",302);return}
         if r.URL.Query().Get("path")=="oversized" {io.WriteString(w,strings.Repeat(" ",5<<20));return}
         if r.URL.Query().Get("path")=="invalid" {io.WriteString(w,"??!");return}
         json.NewEncoder(w).Encode(map[string]any{"path":r.URL.Query().Get("path"),"entries":[]int{}})
      case "/api/mkdir":json.NewEncoder(w).Encode(map[string]any{"name":r.URL.Query().Get("name"),"dir":true})
      case "/api/upload":
         b,err:=io.ReadAll(r.Body);if err!=nil{http.Error(w,"interrupted",400);return}
         name:=r.URL.Query().Get("name");mu.Lock();if _,exists:=uploads[name];exists{mu.Unlock();http.Error(w,"collision",409);return};uploads[name]=b;mu.Unlock()
         w.WriteHeader(201);json.NewEncoder(w).Encode(map[string]any{"name":name,"size":len(b)})
      case "/api/download":
         mu.Lock();b,ok:=uploads[r.URL.Query().Get("path")];mu.Unlock();if !ok{http.NotFound(w,r);return};w.Header().Set("Content-Length",fmt.Sprint(len(b)));w.Write(b)
      case "/trap":io.WriteString(w,`{"followed":true}`)
      default:http.NotFound(w,r)
    }
  }))
  s.TLS=&tls.Config{Certificates:[]tls.Certificate{{Certificate:[][]byte{der},PrivateKey:key}}};s.StartTLS();defer s.Close()
  digest:=sha256.Sum256(der);e=os.WriteFile(os.Args[1],[]byte(s.URL+"\n"+hex.EncodeToString(digest[:])+"\n"),0600);if e!=nil{panic(e)}
  select{}
}
