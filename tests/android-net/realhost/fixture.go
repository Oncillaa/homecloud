// Host integration fixture: real production CloudServer.serve; listener/cert only are adapted to isolated loopback.
package main
import("crypto/ecdsa";"crypto/elliptic";"crypto/rand";"crypto/sha256";"crypto/tls";"crypto/x509";"crypto/x509/pkix";"encoding/hex";"math/big";"net";"net/http";"net/http/httptest";"os";"time")
func main(){
 shared,e:=os.MkdirTemp("","hc-e2e-shared");if e!=nil{panic(e)};defer os.RemoveAll(shared)
 netip,subnet,_:=net.ParseCIDR("127.0.0.1/8");real,e:=startBoundCloud(netip,subnet,shared,time.Hour);if e!=nil{panic(e)};defer real.Stop()
 key,_:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader)
 crt:= &x509.Certificate{SerialNumber:big.NewInt(2),Subject:pkix.Name{CommonName:"fixture"},NotBefore:time.Now().Add(-time.Hour),NotAfter:time.Now().Add(time.Hour),KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},IPAddresses:[]net.IP{net.ParseIP("127.0.0.1"),net.ParseIP("192.168.53.11")}}
 der,e:=x509.CreateCertificate(rand.Reader,crt,crt,&key.PublicKey,key);if e!=nil{panic(e)}
 s:=httptest.NewUnstartedServer(http.HandlerFunc(real.serve));s.TLS=&tls.Config{Certificates:[]tls.Certificate{{Certificate:[][]byte{der},PrivateKey:key}}};s.StartTLS();defer s.Close()
 digest:=sha256.Sum256(der);e=os.WriteFile(os.Args[1],[]byte(s.URL+"\n"+hex.EncodeToString(digest[:])+"\n"+real.Token+"\n"),0600);if e!=nil{panic(e)}
 select{}
}
