"""Capture bounded official documentation responses without executing transactions."""
import argparse
import datetime
import hashlib
import json
import pathlib
import urllib.request

parser = argparse.ArgumentParser()
parser.add_argument('--output', required=True)
args = parser.parse_args()
root = pathlib.Path(args.output)
root.mkdir(parents=True, exist_ok=True)
records = []
for name in ['what-is-elysium', 'hypercore-market-data', 'el1read', 'trading-on-hypercore-from-elysium', 'token-bridging-on-elysium', 'connecting-to-elysium']:
    url = 'https://testnet.elysium.kinetiq.xyz/docs/' + name
    record = {'url': url, 'observedAt': datetime.datetime.now(datetime.timezone.utc).isoformat()}
    try:
        with urllib.request.urlopen(url, timeout=20) as response:
            body = response.read(2000001)
            if len(body) > 2000000:
                raise ValueError('documentation size limit exceeded')
            record.update(status=response.status, finalURL=response.url, sha256=hashlib.sha256(body).hexdigest())
        (root / (name + '.html')).write_bytes(body)
    except Exception as error:
        record['error'] = str(error)
    records.append(record)
(root / 'sources.json').write_text(json.dumps(records, indent=2))
print(json.dumps(records, indent=2))
