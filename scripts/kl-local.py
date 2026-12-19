"""Run regressions against the local fixture API through the built frontend."""
import os, subprocess, pathlib, json
results={}
root=pathlib.Path.cwd()/'experiments/track-kl'
for name in ['testnet','wallet','terminal','integration','accessibility','stream','ghi','semantics','typography','browser','orders','native','capabilities','interactions','elysium']:
    with (root/(name+'.log')).open('w') as out:
        run=subprocess.run(['npm','run','verify:'+name],cwd='frontend',env=dict(os.environ,BASE_URL='http://127.0.0.1:3106',ARTIFACT_DIR=str(root/('.artifacts/'+name))),stdout=out,stderr=subprocess.STDOUT,timeout=240)
    results[name]=run.returncode
    (root/'fixture.json').write_text(json.dumps(results,indent=2)+'\n')
if any(results.values()):raise SystemExit(1)
