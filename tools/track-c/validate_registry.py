"""Validate the closed research registry without enabling application routing."""
import json
import pathlib

READS = {'marketDiscovery', 'marketMetadata', 'groupedQuestions', 'orderBooks', 'prices', 'liquidityAnalytics', 'accountBalances', 'outcomeBalances', 'positionOwnership', 'settlementReporting'}
OPERATIONS = READS | {'orderSubmission', 'orderCancellation', 'orderStatus', 'executionReconciliation', 'settlementExecution', 'assetBridging', 'builderFees', 'ecosystemIncentives', 'cryptographicStateVerification'}


def validate(registry):
    if registry.get('schemaVersion') != 1:
        raise ValueError('unsupported schema')
    seen = set()
    for row in registry['operations']:
        key = (row['network'], row['operation'])
        if key in seen or row['network'] not in {'mainnet', 'testnet'} or row['operation'] not in OPERATIONS:
            raise ValueError('invalid or duplicate network-operation identity')
        seen.add(key)
        statuses = {'Experimentally verified', 'Officially documented but untested', 'Partially verified', 'Unverified', 'Unsupported', 'Temporarily unavailable', 'Not required under the selected architecture'}
        if row['elysiumStatus'] not in statuses or row['hyperliquidStatus'] not in statuses:
            raise ValueError('invalid verification classification')
        if type(row['enabled']) is not bool:
            raise ValueError('enabled must be a boolean')
        if row['enabled']:
            if row['operation'] not in READS or row['selectedProvider'] != 'hyperliquid' or row['hyperliquidStatus'] not in {'Experimentally verified', 'Partially verified'}:
                raise ValueError('unverified or financial capability enabled')
        elif row['selectedProvider'] is not None or not row['blocker']:
            raise ValueError('disabled capability requires an explicit blocker')
        for field in ['evidence', 'observedOn', 'trust', 'dependencies', 'migrationCondition']:
            if not row.get(field):
                raise ValueError('missing evidence or policy field')
    if seen != {(network, operation) for network in ['mainnet', 'testnet'] for operation in OPERATIONS}:
        raise ValueError('incomplete per-network inventory')


if __name__ == '__main__':
    source = pathlib.Path(__file__).resolve().parents[2] / 'docs/research/track-c/capabilities.json'
    validate(json.loads(source.read_text()))
    print('Validated 38 network-operation entries; financial writes remain disabled.')
