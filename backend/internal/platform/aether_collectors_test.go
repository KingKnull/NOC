package platform

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
	"testing"
)

func collectorGzip(t *testing.T, raw []byte) []byte {
	t.Helper();var body bytes.Buffer
	w:=gzip.NewWriter(&body)
	if _,err:=w.Write(raw);err!=nil {t.Fatal(err)}
	if err:=w.Close();err!=nil {t.Fatal(err)}
	return body.Bytes()
}

func TestCollectorEncodingBoundsAndWireAccounting(t *testing.T) {
	plain:=[]byte(`{"metrics":[]}`)
	compressed:=collectorGzip(t,plain)
	for name,tc:=range map[string]struct{body []byte;encoding string;bad bool}{
		"identity":{plain,"identity",false},"legacy":{plain,"",false},"gzip":{compressed,"gzip",false},
		"unknown":{compressed,"br",true},"truncated":{compressed[:len(compressed)-2],"gzip",true},
		"trailing":{append(append([]byte{},compressed...),1),"gzip",true},
		"multistream":{append(append([]byte{},compressed...),compressed...),"gzip",true},
		"wire_limit":{bytes.Repeat([]byte("x"),collectorWireLimit+1),"identity",true},
		"inflate_limit":{collectorGzip(t,bytes.Repeat([]byte("x"),collectorWireLimit+1)),"gzip",true},
	} {
		t.Run(name,func(t *testing.T){
			r:=httptest.NewRequest("POST","https://fixture.invalid/",bytes.NewReader(tc.body));r.Header.Set("Content-Type","application/json");if tc.encoding!="" {r.Header.Set("Content-Encoding",tc.encoding)}
			_,wire,err:=readTelegrafBatchSized(r)
			if (err!=nil)!=tc.bad {t.Fatalf("encoding validation mismatch: %v",err)}
			if !tc.bad && wire!=len(tc.body) {t.Fatal("capacity did not account actual wire bytes")}
		})
	}
	t.Run("crc",func(t *testing.T){bad:=append([]byte{},compressed...);bad[len(bad)-5]^=0xff;r:=httptest.NewRequest("POST","https://fixture.invalid",bytes.NewReader(bad));r.Header.Set("Content-Encoding","gzip");r.Header.Set("Content-Type","application/json");if _,_,err:=readTelegrafBatchSized(r);err==nil {t.Fatal("corrupt gzip accepted")}})
	t.Run("duplicate_header",func(t *testing.T){r:=httptest.NewRequest("POST","https://fixture.invalid",bytes.NewReader(compressed));r.Header.Set("Content-Type","application/json");r.Header.Add("Content-Encoding","gzip");r.Header.Add("Content-Encoding","identity");if _,_,err:=readTelegrafBatchSized(r);err==nil {t.Fatal("ambiguous encoding headers accepted")}})
}

func TestAetherExportIsExplicitScopedAndPreservesApprovedInputs(t *testing.T) {
	f,connector,token:=telegrafFixture(t);connector=approveTelegraf(t,f,proposeTelegraf(t,f,connector))
	f.s.Config.PublicURL="https://noc.fixture.invalid"
	path:="/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-config"
	legacy:=f.do("GET",path,nil,0,true);if legacy.Code!=200 {t.Fatal(legacy.Code)}
	legacyConfig:=Str(decodeObject(t,legacy),"config")
	response:=f.do("GET",path+"?runtime=aether",nil,0,true);if response.Code!=200 {t.Fatal(response.Code,response.Body.String())}
	body:=decodeObject(t,response);native:=Str(body,"config")
	legacyInputs,_,_:=strings.Cut(legacyConfig,"\n[[outputs.http]]\n")
	if !strings.HasPrefix(native,legacyInputs) || !strings.Contains(native,"[[outputs.aether]]") || strings.Contains(native,"[[outputs.http]]") || strings.Contains(native,token) || !strings.Contains(native,Str(monitoringProfile(connector,"collector_config"),"definition_hash")) || Str(body,"qualification")!="UNQUALIFIED" || Str(body,"migration_warning")=="" {t.Fatal("native export changed scope or misrepresented qualification")}
	for _,query:=range []string{"?runtime=unknown","?runtime=","?runtime=aether&runtime=telegraf"} {if got:=f.do("GET",path+query,nil,0,true);got.Code!=400 {t.Fatal("ambiguous runtime allowed",got.Code)}}
	f.s.Config.PublicURL="http://127.0.0.1"
	if got:=f.do("GET",path+"?runtime=aether",nil,0,true);got.Code!=412 {t.Fatal("native export allowed cleartext origin",got.Code)}
	if got:=f.do("GET",path,nil,0,true);got.Code!=200 {t.Fatal("legacy development export changed",got.Code)}
	if _,err:=renderAetherCollector("https://noc.fixture.invalid",connector,Object{"template":"flow_ipfix"});err==nil {t.Fatal("metrics output silently replaced flow protocol")}
}

func TestCompressedTelegrafUsesCurrentAdmissionAndCredentialFences(t *testing.T) {
	f,connector,token:=telegrafFixture(t);connector=approveTelegraf(t,f,proposeTelegraf(t,f,connector))
	store:=&testTelemetryStore{};f.s.Telemetry=store
	definition:=monitoringProfile(connector,"collector_config")
	raw,_:=json.Marshal(telegrafPayload(definition,time.Now(),true));wire:=collectorGzip(t,raw)
	send:=func(credential string,body []byte)*httptest.ResponseRecorder {
		r:=httptest.NewRequest("POST","/api/v1/ingest/"+f.connector+"/telegraf",bytes.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("Content-Encoding","gzip");r.Header.Set("Authorization","Bearer "+credential);w:=httptest.NewRecorder();f.s.ServeHTTP(w,r);return w
	}
	if got:=send("wrong-credential",wire);got.Code!=http.StatusUnauthorized || store.Writes!=0 {t.Fatal("gzip bypassed credential gate",got.Code)}
	if got:=send(token,wire);got.Code!=http.StatusNoContent || store.Writes!=1 || len(store.Samples)==0 {t.Fatal("compressed current batch not admitted",got.Code,got.Body.String())}
	for _,sample:=range store.Samples {if sample.Metric["workspace_id"]!=CoreWorkspace || sample.Metric["connector_id"]!=f.connector || sample.Metric["asset_id"]!=f.asset {t.Fatal("compressed batch lost server-owned scope")}}
	if got:=send(token,collectorGzip(t,[]byte(`{"metrics":[],"metrics":[]}`)));got.Code!=400 || store.Writes!=1 {t.Fatal("compressed duplicate JSON bypassed strict parser",got.Code)}
	f.s.credential[f.connector]=struct{WS,Hash string}{CoreWorkspace,HashToken("rotated-credential")}
	if got:=send(token,wire);got.Code!=401 || store.Writes!=1 {t.Fatal("retired credential replay accepted",got.Code)}
}
