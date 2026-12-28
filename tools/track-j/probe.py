"""Public read-only Track J capture. Run with Python 3 and curl."""
import time
import datetime
import json
import subprocess
from concurrent.futures import ThreadPoolExecutor


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def capture(net):
    test = net == 'testnet'
    rpc = 'https://' + ('testnet-' if test else '') + 'rpc.elysium.kinetiq.xyz'
    hl = 'https://api.hyperliquid' + ('-testnet' if test else '') + '.xyz/info'
    log = {}

    def read(key, query, direct=False):
        rec = log[key] = dict(start=now(), request=query)
        try:
            data = json.loads(subprocess.check_output([
                'curl', '-fsS', '--max-time', '12', '-H', 'Content-Type: application/json',
                '-d', json.dumps(query), hl if direct else rpc]))
            rec['result'] = data if direct or isinstance(data, list) else data.get('result', data)
            return rec['result']
        except (ValueError, subprocess.CalledProcessError) as err:
            rec['failure'] = str(err)
        finally:
            rec['end'] = now()

    def call(key, method, *params):
        return read(key, dict(jsonrpc='2.0', id=1, method=method, params=params))

    def info(kind, **args):
        return read(kind, dict(type=kind, **args), True)

    try:
        chain = call('chain', 'eth_chainId')
        if int(chain, 16) != (99801 if test else 99901):
            raise ValueError(chain)
        meta = info('outcomeMeta')
        market = meta['outcomes'][0]
        for item in meta['outcomes'][:10]:
            book = info('l2Book', coin='#'+str(item['outcome'])+'0')
            if book and all(book['levels']):
                market = item
                break
        outcome = market['outcome']
        log['outcomeMeta']['result'] = market
        asset = 100000000 + 10 * outcome
        assert 0 <= outcome and asset < 2**32
        user = '0x' + '0'*40
        block = call('head', 'eth_blockNumber')
        int(block, 16)

        def header(key):
            data = call(key, 'eth_getBlockByNumber', block, False)
            if isinstance(data, dict):
                data.pop('transactions', None)
            return data

        header('before')

        batch = []
        def probe(key, addr, *args, selector=''):
            data = '0x' + selector + ''.join(f'{x:064x}' for x in args)
            batch.append(dict(jsonrpc='2.0', id=key, method='eth_call',
                              params=[dict(to=f'0x{addr:040x}', data=data), 'latest']))

        probe('status', 0xe15, selector='200d2ed2')
        probe('snapshot', 0xe15, 0, selector='11824007')
        probe('height', 0x809)
        probe('outcomeStatus', 0x814, outcome)
        probe('spotPx', 0x808, asset)
        probe('bbo', 0x80e, asset)
        probe('bookInfo', 0x8f1, asset)
        for side in range(2):
            probe('page'+str(side), 0x8f0, asset, side, 0)
        probe('spotBalance', 0x801, 0, asset)
        probe('fillsInfo', 0x8f4, 0)
        probe('fills', 0x8f2, 0, 0)
        probe('orders', 0x8fc, 0, asset, 48)
        probe('lanes', 0x3335, selector='8ead9394')
        probe('missingArgument', 0x814)
        batch.append(dict(jsonrpc='2.0', id='block', method='eth_blockNumber', params=[]))
        for i, group in enumerate([batch[1:4], batch[4:7], batch[7:10],
                                   batch[10:13], batch[13:15]]):
            time.sleep(2)
            read('live'+str(i), [batch[0], *group, batch[-1]])
            if i == 1:
                info('l2Book', coin='#'+str(outcome)+'0')
        header('after')
        for kind in ('spotClearinghouseState', 'userFills', 'openOrders'):
            data = info(kind, user=user)
            if data is not None:
                rows = data['balances'] if isinstance(data, dict) else data
                log[kind]['result'] = dict(count=len(rows), matching=[
                    row for row in rows if row['coin'] in ('#'+str(outcome)+'0', '+'+str(outcome)+'0')][:5])
    finally:
        with open(net+'.json', 'w') as out:
            json.dump(dict(rpc=rpc, info=hl, reads=log), out, indent=2)


if __name__ == '__main__':
    with ThreadPoolExecutor(2) as pool:
        list(pool.map(capture, ['mainnet', 'testnet']))
