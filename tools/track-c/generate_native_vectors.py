"""Generate OFFLINE vectors with pinned official SDK source. No RPC or signing wallet calls.

Use a temporary venv with hyperliquid-python-sdk==0.22.0 and pass --reference
the downloaded signing.py from official commit 8d8e554faf30b53be91deb69679aba4ee8cdf626.
The deterministic public test key bytes([1])*32 MUST NEVER be funded.
"""
import argparse
import datetime
import hashlib
import importlib.util
import json
import pathlib
import msgpack
from eth_account import Account
from eth_account.messages import encode_typed_data
from eth_utils import keccak

p = argparse.ArgumentParser(description=__doc__)
p.add_argument('--reference', required=True)
p.add_argument('--output', required=True)
args = p.parse_args()
reference = pathlib.Path(args.reference)
if hashlib.sha256(reference.read_bytes()).hexdigest() != '938ec0a1f9611874b423ca946696e19a71d32d14709f521ea5d526f4398c0b85':
    raise ValueError('reference source does not match the pinned official SDK commit')
spec = importlib.util.spec_from_file_location('official_reference_signing', reference)
sdk = importlib.util.module_from_spec(spec)
spec.loader.exec_module(sdk)
wallet = Account.from_key(bytes([1]) * 32)  # PUBLIC TEST KEY; no network or real account
now = datetime.datetime(2026, 12, 16, 15, tzinfo=datetime.timezone.utc)
nonce = int(now.timestamp() * 1000)
expires = nonce + 120000
rows = []
for network in ['testnet', 'mainnet']:
    for purpose in ['buy', 'sell', 'cancel', 'cancelByCloid']:
        tif = 'Gtc' if purpose == 'buy' else 'Alo'
        cloid = '0x1234567890abcdef1234567890abcdef'
        if purpose in ['buy', 'sell']:
            wire = sdk.order_request_to_order_wire(dict(coin='#629580', is_buy=purpose == 'buy', sz=20.0, limit_px=0.1, order_type={'limit': {'tif': tif}}, reduce_only=False, cloid=sdk.Cloid.from_str(cloid)), 100629580)
            action = sdk.order_wires_to_order_action([wire])
        elif purpose == 'cancel':
            action = {'type': 'cancel', 'cancels': [{'a': 100629580, 'o': 9007199254740993}]}
        else:
            action = {'type': 'cancelByCloid', 'cancels': [{'asset': 100629580, 'cloid': cloid}]}
        ah = sdk.action_hash(action, None, nonce, expires)
        typed = sdk.l1_payload(sdk.construct_phantom_agent(ah, network == 'mainnet'))
        encoded = encode_typed_data(full_message=typed)
        digest = keccak(b'\x19' + encoded.version + encoded.header + encoded.body)
        signature = sdk.sign_l1_action(wallet, action, None, nonce, expires, network == 'mainnet')
        assert sdk.recover_agent_or_user_from_l1_action(action, signature, None, nonce, expires, network == 'mainnet').lower() == wallet.address.lower()
        rows.append(dict(network=network, purpose=purpose, owner=wallet.address.lower(), now=now.isoformat(), nonce=str(nonce), expiresAfter=str(expires), action=action, messagePack=msgpack.packb(action).hex(), actionHash='0x' + ah.hex(), digest='0x' + digest.hex(), signature=signature))
out = dict(referenceCommit='8d8e554faf30b53be91deb69679aba4ee8cdf626', referenceSHA256=hashlib.sha256(reference.read_bytes()).hexdigest(), note='OFFLINE compatibility only. Public deterministic test key; never fund. Order constraints are not protocol execution proof.', vectors=rows)
pathlib.Path(args.output).write_text(json.dumps(out, indent=2) + '\n')
print(f'{len(rows)} official-reference vectors generated and independently recovered')
