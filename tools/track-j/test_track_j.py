"""Offline replay of December 28 observations and unsigned EL1Actions vectors."""
import json
import unittest
from decimal import Decimal
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2] / 'experiments/track-j/2026-12-28'


def words(widths, *values):
    if len(widths) != len(values) or any(
            type(v) is not int or not 0 <= v < 1 << w for w, v in zip(widths, values)):
        raise ValueError("invalid unsigned field")
    return b''.join(v.to_bytes(32, 'big') for v in values)


def asset(outcome, side):
    words([32, 1], outcome, side)
    value = 100_000_000 + outcome * 10 + side
    words([32], value)
    return value


def action(number, *fields):
    widths = {1: [32, 1, 64, 64, 1, 8, 128], 10: [32, 64],
              11: [32, 128], 17: [8, 32, 32, 64]}
    payload = words(widths[number], *fields)
    if number == 17:
        op, question, outcome, size = fields
        if (op > 3 or (op < 2 and question) or (op == 2 and outcome)
                or not size or size % 10**8):
            raise ValueError("invalid outcome operation")
    if number == 1 and (fields[5] not in (1, 2, 3) or not fields[2]
                        or not fields[3] or fields[3] % 10**8):
        raise ValueError("invalid outcome order")
    return b'\x01' + number.to_bytes(3, 'big') + payload


def payout(status, value):
    words([8, 64], status, value)
    return Decimal(value).scaleb(-8) if status == 2 and value <= 10**8 else None


class TrackJ(unittest.TestCase):
    def test_vectors(self):
        a = asset(30003, 0)
        self.assertEqual(asset(30003, 1), 100300031)
        for n, fields, expected in [
            (1, (a, 1, 49000000, 2000000000, 0, 1, 42),
             '01000001 5fa74fe 1 2ebae40 77359400 0 1 2a'),
            (10, (a, 41), '0100000a 5fa74fe 29'),
            (11, (a, 42), '0100000b 5fa74fe 2a'),
            (17, (0, 0, 30003, 100000000), '01000011 0 0 7533 5f5e100'),
            (17, (1, 0, 30003, 100000000), '01000011 1 0 7533 5f5e100'),
            (17, (2, 2008, 0, 100000000), '01000011 2 7d8 0 5f5e100'),
            (17, (3, 2008, 30003, 100000000), '01000011 3 7d8 7533 5f5e100'),
        ]:
            header, *body = expected.split()
            self.assertEqual(action(n, *fields).hex(), header + ''.join(
                x.zfill(64) for x in body))

    def test_limits(self):
        for args in [(30003, 2), (419496730, 0), (-1, 0)]:
            self.assertRaises(ValueError, asset, *args)
        for args in [(17, 0, 1, 1, 10**8), (17, 2, 1, 1, 10**8),
                     (17, 1, 0, 1, 0), (17, 3, 1, 1, 1), (10, 1, 2**64)]:
            self.assertRaises(ValueError, action, *args)
        for status in [0, 1, 3, 4]:
            self.assertIsNone(payout(status, 50000000))
        self.assertEqual(payout(2, 0), 0)

    def test_replay(self):
        for network, chain in [('mainnet', 99901), ('testnet', 99801)]:
            r = json.loads((ROOT / (network+'.json')).read_text())['reads']
            self.assertEqual(int(r['chain']['result'], 16), chain)
            self.assertEqual(r['before']['result']['hash'], r['after']['result']['hash'])
            o = r['outcomeMeta']['result']['outcome']
            a = asset(o, 0)
            abi = {'status': (0xe15, bytes.fromhex('200d2ed2')),
                   'snapshot': (0xe15, bytes.fromhex('11824007') + words([64], 0)),
                   'height': (0x809, b''), 'outcomeStatus': (0x814, words([32], o)),
                   'spotBalance': (0x801, words([160, 64], 0, a)),
                   'fillsInfo': (0x8f4, words([160], 0)),
                   'fills': (0x8f2, words([160, 64], 0, 0)),
                   'orders': (0x8fc, words([160, 32, 16], 0, a, 48)),
                   'lanes': (0x3335, bytes.fromhex('8ead9394')),
                   'missingArgument': (0x814, b'')}
            for name, address in [('spotPx', 0x808), ('bbo', 0x80e), ('bookInfo', 0x8f1)]:
                abi[name] = address, words([32], a)
            for side in range(2):
                abi['page'+str(side)] = 0x8f0, words([32, 8, 64], a, side, 0)
            values = {}
            pins = []
            for i in range(5):
                group = r['live'+str(i)]
                replies = {x['id']: x for x in group['result']}
                for req in group['request']:
                    key = req['id']
                    if key == 'block':
                        continue
                    address, data = abi[key]
                    self.assertEqual(req['params'], [dict(to=f'0x{address:040x}',
                                                          data='0x'+data.hex()), 'latest'])
                    reply = replies[key]
                    if chain == 99901:
                        self.assertEqual(reply['result'], '0x')
                        continue
                    if key == 'missingArgument':
                        self.assertEqual(reply['error']['code'], 3)
                        continue
                    raw = bytes.fromhex(reply['result'][2:])
                    self.assertEqual(len(raw) % 32, 0)
                    values[key] = [int.from_bytes(raw[j:j+32], 'big')
                                   for j in range(0, len(raw), 32)]
                if chain == 99801:
                    state, reason, _, h, ms, _, age, epoch = values['status']
                    self.assertEqual((state, reason, epoch), (0, 0, 0))
                    self.assertLess(age, 2000)
                    pins.append((h, ms))
        self.assertEqual(values['snapshot'], [*pins[0], 1798481676, 38789973, 0])
        self.assertEqual(values['height'], [pins[0][0]])
        self.assertEqual(values['outcomeStatus'], [1, 0, 2008])
        book = r['l2Book']['result']
        self.assertEqual(book['coin'], '#300030')
        self.assertLess(abs(book['time'] - pins[1][1]), 1000)
        self.assertEqual(values['bookInfo'], [8, 0, 1, 1])
        self.assertEqual(values['spotPx'], [50000000])
        for side, (level,) in enumerate(book['levels']):
            px = Decimal(level['px']).scaleb(8)
            self.assertEqual(values['bbo'][side], px)
            self.assertEqual(values['page'+str(side)], [32, 1, px, Decimal(level['sz']), level['n']])
        self.assertEqual(values['spotBalance'], [0, 0, 0])
        self.assertEqual(values['fillsInfo'], [0, 0, 0, 0, pins[3][0]+3])
        self.assertEqual(values['fills'], [32, 0])
        self.assertEqual(values['orders'], [96, pins[3][0]+3, 0, 0])
        self.assertEqual(values['lanes'], [32, 2, 0x3333, 0x3334])
        old = json.loads((ROOT / 'historical.json').read_text())
        self.assertIn('EL1ReadUnavailable(2)', old['bbo']['result']['error']['message'])


if __name__ == '__main__':
    unittest.main()
