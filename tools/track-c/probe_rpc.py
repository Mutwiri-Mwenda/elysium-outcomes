"""Make five bounded, read-only calls to each officially documented public RPC."""
import argparse
import datetime
import json
import pathlib
import subprocess

parser = argparse.ArgumentParser()
parser.add_argument('--output', required=True)
args = parser.parse_args()
root = pathlib.Path(args.output)
root.mkdir(parents=True, exist_ok=True)
records = []
for network, endpoint in [('testnet', 'https://testnet-rpc.elysium.kinetiq.xyz'), ('mainnet', 'https://rpc.elysium.kinetiq.xyz')]:
    for method, params in [('eth_chainId', []), ('eth_getBlockByNumber', ['latest', False]), ('eth_getBlockByNumber', ['safe', False]), ('eth_getBlockByNumber', ['finalized', False]), ('eth_gasPrice', [])]:
        request = {'jsonrpc': '2.0', 'id': 1, 'method': method, 'params': params}
        record = {'network': network, 'endpoint': endpoint, 'observedAt': datetime.datetime.now(datetime.timezone.utc).isoformat(), 'request': request}
        try:
            result = subprocess.run(['curl', '--silent', '--show-error', '--max-time', '15', '--max-filesize', '262144', '--write-out', '\n%{http_code}', endpoint, '-H', 'Content-Type: application/json', '--data-binary', '@-'], input=json.dumps(request), capture_output=True, text=True, timeout=20, check=True)
            body, status = result.stdout.rsplit('\n', 1)
            record.update(httpStatus=int(status), rawResponse=body, response=json.loads(body))
        except Exception as error:
            record['error'] = str(error)
        records.append(record)
(root / 'rpc-curl.json').write_text(json.dumps(records, indent=2))
print(json.dumps([{'network': r['network'], 'method': r['request']['method'], 'error': r.get('error'), 'rpcError': r.get('response', {}).get('error')} for r in records], indent=2))
