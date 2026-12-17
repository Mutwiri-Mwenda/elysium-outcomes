"""Targeted bounded Elysium interface recheck; no ABI guesses, RPC or transactions."""
import argparse
import datetime
import hashlib
from html.parser import HTMLParser
import json
import pathlib
import urllib.request

class Text(HTMLParser):
    def __init__(self):
        super().__init__()
        self.skip = 0
        self.parts = []
    def handle_starttag(self, tag, attrs):
        if tag in ('script', 'style'):
            self.skip += 1
    def handle_endtag(self, tag):
        if tag in ('script', 'style'):
            self.skip = max(0, self.skip - 1)
    def handle_data(self, value):
        if not self.skip:
            self.parts.append(value)

p = argparse.ArgumentParser(description=__doc__)
p.add_argument('--output', required=True)
args = p.parse_args()
root = pathlib.Path(args.output)
root.mkdir(parents=True, exist_ok=True)
records = []
for name in ['el1read', 'hypercore-market-data', 'trading-on-hypercore-from-elysium', 'contract-addresses']:
    url = 'https://testnet.elysium.kinetiq.xyz/docs/' + name
    row = dict(url=url, observedAt=datetime.datetime.now(datetime.timezone.utc).isoformat())
    try:
        with urllib.request.urlopen(url, timeout=15) as response:
            body = response.read(2000001)
            if len(body) > 2000000:
                raise ValueError('response exceeds size bound')
            row.update(status=response.status, finalURL=response.url, sha256=hashlib.sha256(body).hexdigest())
        (root / (name + '.html')).write_bytes(body)
        parser = Text()
        parser.feed(body.decode('utf-8'))
        (root / (name + '.txt')).write_text(' '.join(' '.join(parser.parts).split()) + '\n')
    except Exception as error:
        row['error'] = str(error)
    records.append(row)
(root / 'sources.json').write_text(json.dumps(records, indent=2) + '\n')
print(json.dumps(records, indent=2))
