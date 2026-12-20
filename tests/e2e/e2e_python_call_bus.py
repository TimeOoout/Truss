import os, json, pathlib, shutil, subprocess, sys, time, tempfile, urllib.request, urllib.error, zipfile
ROOT=pathlib.Path(__file__).resolve().parents[2]
TRUSS=os.environ.get("TRUSS_TEST_BIN") or str(ROOT/"bin"/"truss.exe")
BASE=ROOT/".cache"/"e2e-py-call-bus"
if BASE.exists(): shutil.rmtree(BASE)
BASE.mkdir(parents=True)
target_py='''from truss_sdk import Plugin, Tool, serve, publish
def echo(data): return {"echo": data}
def pub(_data):
    publish("topic", {"x": 2}); return {"ok": True}
serve(Plugin(name="e2e-py-target", tools=[Tool("Echo", echo), Tool("Pub", pub)]))
'''
caller_py='''from truss_sdk import Plugin, Tool, serve, call, publish, subscribe
last = {"data": None}
def subscribe_topic(data):
    last["data"] = data
def do_sub(_data):
    subscribe("topic", subscribe_topic); return {"ok": True}
def do_call(_data):
    return {"called": call("e2e-py-target", "Echo", {"x": 1})}
def do_pub(_data):
    publish("topic", {"x": 2}); return {"ok": True}
def do_last(_data):
    return {"last": last["data"]}
serve(Plugin(name="e2e-py-call", tools=[Tool("Sub", do_sub), Tool("Call", do_call), Tool("Pub", do_pub), Tool("Last", do_last)]))
'''
def mk_manifest(name, tools, deps=None, caps=None):
    d={"name":name,"version":"1.0.0","publisher":"github.com/timeooout","mode":"python","sdk":True,
       "dependencies": deps or {},"capabilities":{"requires": caps or []},
       "tools":tools,"runtime":{"command":"plugin.py","health":{"type":""}},"metadata":{}}
    return {"apiVersion":"truss/v1","declared":d}
def tool(n): return {"name":n,"description":n,"inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}
def write_zip(path, name, py, tools, deps=None, caps=None):
    with zipfile.ZipFile(path,"w",zipfile.ZIP_DEFLATED) as z:
        z.writestr("manifest.json", json.dumps(mk_manifest(name,tools,deps,caps)))
        z.writestr("plugin.py",py)
        z.write(ROOT/"sdk"/"python"/"truss_sdk.py","truss_sdk.py")
target_zip=BASE/"target.zip"; caller_zip=BASE/"caller.zip"
write_zip(target_zip,"e2e-py-target",target_py,[tool("Echo"), tool("Pub")],None,["bus.publish"])
deps={"hard":[{"name":"e2e-py-target","versionRange":"1.0.0","onFailure":"abort"}]}
write_zip(caller_zip,"e2e-py-call",caller_py,[tool(x) for x in ["Sub","Call","Pub","Last"]],deps,["plugin.call","bus.publish","bus.subscribe"])
port=17923; data=BASE/"data"; log=open(BASE/"server.log","wb")
run_cwd=pathlib.Path(tempfile.gettempdir())/"truss-e2e-py-call-bus-run"
if run_cwd.exists(): shutil.rmtree(run_cwd, ignore_errors=True)
run_cwd.mkdir(parents=True, exist_ok=True)
server=subprocess.Popen([TRUSS,"-addr",f"127.0.0.1:{port}","-data",str(data),"-idle-timeout","0"],cwd=str(run_cwd),stdout=log,stderr=subprocess.STDOUT)
baseurl=f"http://127.0.0.1:{port}"
def request(method,path,body=None,token=None):
    req=urllib.request.Request(baseurl+path,data=body,method=method)
    if token: req.add_header("X-Truss-Token",token)
    if body is not None and not isinstance(body,(bytes,bytearray)):
        req.add_header("Content-Type","application/json"); req.data=json.dumps(body).encode()
    try:
        with urllib.request.urlopen(req,timeout=90) as r: return r.status,r.read().decode("utf-8","replace")
    except urllib.error.HTTPError as e: return e.code,e.read().decode("utf-8","replace")
try:
    tokf=data/"admin.token"
    for _ in range(150):
        if tokf.exists() and tokf.stat().st_size:
            try:
                c,_=request("GET","/healthz")
                if c==200: break
            except Exception: pass
        time.sleep(0.2)
    else: sys.exit("server not ready")
    tok=tokf.read_text(encoding="utf-8").strip()
    for z in [target_zip,caller_zip]:
        c,o=request("POST","/v1/plugins/install",z.read_bytes(),tok)
        print("install",z.name,c,o[:300],flush=True)
        if c!=200: sys.exit("install failed")
    proj=BASE/"proj"; (proj/"truss.project").mkdir(parents=True)
    (proj/"truss.project"/"project.json").write_text(json.dumps({
        "schemaVersion":"twc/v1","name":"e2e-py-call","description":"call/bus","acceptance":["ok"],
        "plugins":{"github.com/timeooout/e2e-py-target":{"version":"1.0.0"},"github.com/timeooout/e2e-py-call":{"version":"1.0.0"}},
        "permissions":["plugin.call","bus.publish","bus.subscribe"]}),encoding="utf-8")
    (proj / "truss.project" / "workflows").mkdir(parents=True, exist_ok=True)
    (proj/"truss.project"/"workflows"/"default.json").write_text(json.dumps({"schemaVersion":"twc/v1","nodes":[
        {"id":"sub","plugin":"github.com/timeooout/e2e-py-call","tool":"Sub","outputs":["sub"]},
        {"id":"call","plugin":"github.com/timeooout/e2e-py-call","tool":"Call","after":["sub"],"outputs":["call"]},
        {"id":"pub","plugin":"github.com/timeooout/e2e-py-target","tool":"Pub","after":["call"],"outputs":["pub"]},
        {"id":"last","plugin":"github.com/timeooout/e2e-py-call","tool":"Last","after":["pub"],"outputs":["last"]}
    ]}),encoding="utf-8")
    c,o=request("POST","/v1/project/run",{"dir":str(proj)},tok)
    print("project run",c,o[:2500],flush=True)
    if c!=200 or '"echo"' not in o or '"x": 2' not in o and '"x":2' not in o: sys.exit("CALL/BUS E2E failed")
    print("PYTHON CALL/BUS E2E OK")
finally:
    server.terminate()
    try: server.wait(timeout=10)
    except Exception: server.kill()
    log.close()
    print((BASE/"server.log").read_text(encoding="utf-8",errors="replace")[-1500:])
