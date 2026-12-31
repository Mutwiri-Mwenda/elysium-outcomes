"""Run existing frontend checks in fixture mode; never weaken their assertions."""
import json,os,pathlib,subprocess,time
root=pathlib.Path(__file__).resolve().parents[2]
results=[]
for name in ['verify:integration','verify:capabilities','verify:native','verify:wallet','verify:orders','verify:testnet','verify:stream','verify:terminal','verify:ghi','verify:semantics','verify:typography','verify:interactions','verify:browser','verify:accessibility']:
 env=dict(os.environ,BASE_URL='http://127.0.0.1:3105',ARTIFACT_DIR=str(root/'experiments/track-j/browser-regressions'/name.replace(':','-')))
 started=time.monotonic()
 try:
  r=subprocess.run(['npm','run',name],cwd=root/'frontend',env=env,capture_output=True,text=True,timeout=240)
  (root/'experiments/track-j'/ (name.replace(':','-')+'.log')).write_text(r.stdout+r.stderr)
  results.append(dict(command='npm run '+name,exitCode=r.returncode,seconds=round(time.monotonic()-started,2)))
 except subprocess.TimeoutExpired:
  results.append(dict(command='npm run '+name,error='240 second timeout'))
 print(results[-1],flush=True)
 (root/'experiments/track-j/frontend-results.json').write_text(json.dumps(results,indent=2)+'\n')
