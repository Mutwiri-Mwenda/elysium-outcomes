import copy
import json
import pathlib
import unittest
from validate_registry import validate


class RegistryTests(unittest.TestCase):
    def setUp(self):
        root = pathlib.Path(__file__).resolve().parents[2]
        self.registry = json.loads((root / 'docs/research/track-c/capabilities.json').read_text())

    def test_inventory(self):
        validate(self.registry)

    def test_financial_enablement_is_rejected(self):
        for row in self.registry['operations']:
            if row['operation'] == 'orderSubmission':
                row.update(enabled=True, selectedProvider='hyperliquid', hyperliquidStatus='Experimentally verified')
                break
        with self.assertRaises(ValueError):
            validate(self.registry)

    def test_network_collision_is_rejected(self):
        self.registry['operations'].append(copy.deepcopy(self.registry['operations'][0]))
        with self.assertRaises(ValueError):
            validate(self.registry)

    def test_unverified_reader_is_rejected(self):
        self.registry['operations'][0]['selectedProvider'] = 'elysium'
        with self.assertRaises(ValueError):
            validate(self.registry)

    def test_missing_blocker_is_rejected(self):
        for row in self.registry['operations']:
            if not row['enabled']:
                row['blocker'] = None
                break
        with self.assertRaises(ValueError):
            validate(self.registry)


if __name__ == '__main__':
    unittest.main()
