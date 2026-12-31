package elysium

import (
	"context"
	"encoding/binary"
)

// ArbSys is the standard ArbOS system precompile, not EL1Read or EL1Write.
// Interface: https://github.com/OffchainLabs/nitro-precompile-interfaces/blob/main/ArbSys.sol
// arbOSVersion() returns 55 + the Nitro ArbOS version. The selector is derived
// from that published signature, not inferred by probing arbitrary selectors.
const arbSys = "0x0000000000000000000000000000000000000064"

type SystemObservation struct {
	Provider          string `json:"provider"`
	BlockNumber       string `json:"blockNumber"`
	Code              string `json:"code"`
	VersionReturn     uint64 `json:"versionReturn"`
	NitroArbOSVersion uint64 `json:"nitroArbOSVersion"`
}

func (c *Client) InspectSystem(ctx context.Context, block string) (SystemObservation, error) {
	var result SystemObservation
	_, err := c.withProvider(ctx, func(ctx context.Context, client *Client) error {
		var e error
		result, e = client.inspectSystem(ctx, block)
		return e
	})
	return result, err
}
func (c *Client) inspectSystem(ctx context.Context, block string) (SystemObservation, error) {
	if _, err := Quantity(block); err != nil {
		return SystemObservation{}, err
	}
	var encoded, code string
	if err := c.read(ctx, "eth_call", []any{map[string]string{"to": arbSys, "data": "0x051038f2"}, block}, &encoded); err != nil {
		return SystemObservation{}, err
	}
	data, err := Data(encoded)
	if err != nil || len(data) != 32 {
		return SystemObservation{}, ErrMalformed
	}
	for _, b := range data[:24] {
		if b != 0 {
			return SystemObservation{}, ErrMalformed
		}
	}
	version := binary.BigEndian.Uint64(data[24:])
	if version < 55 {
		return SystemObservation{}, ErrMalformed
	}
	if err := c.read(ctx, "eth_getCode", []any{arbSys, block}, &code); err != nil {
		return SystemObservation{}, err
	}
	// Empty code is normal for native precompiles and does not invalidate the call.
	return SystemObservation{c.provider, block, code, version, version - 55}, nil
}
