"""Archive a fixed, bounded set of official research sources; never submit actions."""
import argparse
import datetime
import hashlib
import json
import pathlib
import urllib.request

BASE = 'https://hyperliquid.gitbook.io/hyperliquid-docs/'
SOURCES = {
    'hip4': BASE + 'hyperliquid-improvement-proposals-hips/hip-4-outcome-markets.md',
    **{name: BASE + 'for-developers/api/' + name + '.md' for name in (
        'asset-ids', 'exchange-endpoint', 'info-endpoint', 'signing',
        'nonces-and-api-wallets', 'tick-and-lot-size', 'rate-limits-and-user-limits',
        'hip-4-deployer-actions',
    )},
    'builder-codes': BASE + 'trading/builder-codes.md',
    'contract-addresses': 'https://testnet.elysium.kinetiq.xyz/docs/contract-addresses',
    'hackathon-overview': 'https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/overview',
    'hackathon-rules': 'https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/rules',
    'hackathon-guide': 'https://storage.googleapis.com/taikai-storage/others/0c6e1f10-f941-11f1-b8a5-e33cb9dba678hackathon.md',
}

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--output', required=True)
args = parser.parse_args()
root = pathlib.Path(args.output)
root.mkdir(parents=True, exist_ok=True)
records = []
for name, url in SOURCES.items():
    record = dict(name=name, url=url, observedAt=datetime.datetime.now(datetime.timezone.utc).isoformat())
    try:
        with urllib.request.urlopen(url, timeout=15) as response:
            body = response.read(2000001)
            if len(body) > 2000000:
                raise ValueError('source exceeds archive size bound')
            filename = name + ('.md' if url.endswith('.md') else '.html')
            record.update(status=response.status, finalURL=response.url,
                          contentType=response.headers.get('Content-Type'), file=filename,
                          sha256=hashlib.sha256(body).hexdigest())
        (root / filename).write_bytes(body)
    except Exception as error:
        record['error'] = str(error)
    records.append(record)
(root / 'sources.json').write_text(json.dumps(records, indent=2) + '\n')
print(json.dumps([{k: r[k] for k in ('name', 'status', 'error') if k in r} for r in records], indent=2))
