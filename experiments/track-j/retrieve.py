"""Public, read-only evidence capture; no wallet or write methods."""
import datetime, hashlib, json, pathlib, subprocess
root=pathlib.Path(__file__).parent
sources=[('main-docs','https://elysium.kinetiq.xyz/docs')]+[(p,'https://testnet.elysium.kinetiq.xyz/docs/'+p) for p in ['el1read','hypercore-market-data','trading-on-hypercore-from-elysium','contract-addresses','connecting-to-elysium']]
manifest=[]
for name,url in sources:
 out=root/(name+'.html')
 result=subprocess.run(['curl','--silent','--show-error','--location','--max-time','25','--dump-header',str(root/(name+'.headers')),'--output',str(out),'--write-out','%{http_code} %{url_effective}',url],capture_output=True,text=True)
 manifest.append(dict(source=url,retrievedAt=datetime.datetime.now(datetime.timezone.utc).isoformat(),result=result.stdout,error=result.stderr,sha256=hashlib.sha256(out.read_bytes()).hexdigest() if out.exists() else None))
for network,url in [('testnet','https://testnet-rpc.elysium.kinetiq.xyz'),('mainnet','https://rpc.elysium.kinetiq.xyz')]:
 for method,params in [('eth_chainId',[]),('eth_blockNumber',[]),('eth_getBlockByNumber',['latest',False])]:
  result=subprocess.run(['curl','--silent','--show-error','--max-time','25','-H','Content-Type: application/json','--data',json.dumps(dict(jsonrpc='2.0',id=1,method=method,params=params)),url],capture_output=True,text=True)
  data=result.stdout.encode(); name=network+'-'+method+'.json';(root/name).write_bytes(data)
  manifest.append(dict(source=url,method=method,params=params,retrievedAt=datetime.datetime.now(datetime.timezone.utc).isoformat(),exitCode=result.returncode,error=result.stderr,file=name,sha256=hashlib.sha256(data).hexdigest()))
(root/'manifest.json').write_text(json.dumps(manifest,indent=2)+'\n')
