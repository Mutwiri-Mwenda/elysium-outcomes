package elysium

// Return a fresh parameter list so only the validated fields reach the wire.
func readParams(method string, input any) ([]any, error) {
	p, ok := input.([]any)
	if !ok && input != nil {
		return nil, ErrMalformed
	}
	if method == "eth_chainId" || method == "eth_blockNumber" {
		if len(p) != 0 {
			return nil, ErrMalformed
		}
		return []any{}, nil
	}
	if len(p) != 2 {
		return nil, ErrMalformed
	}
	index := 1
	if method == "eth_getBlockByNumber" {
		index = 0
	}
	block, ok := p[index].(string)
	if _, err := Quantity(block); !ok || err != nil {
		return nil, ErrMalformed
	}
	switch method {
	case "eth_getBlockByNumber":
		if full, ok := p[1].(bool); ok && !full {
			return []any{block, false}, nil
		}
	case "eth_getCode":
		if addr, ok := p[0].(string); ok && address(addr) {
			return []any{addr, block}, nil
		}
	case "eth_call":
		m, ok := p[0].(map[string]string)
		if ok && len(m) == 2 && address(m["to"]) && len(m["data"]) <= 2+2*4096 {
			if b, e := Data(m["data"]); e == nil && len(b) >= 4 {
				return []any{map[string]string{"to": m["to"], "data": m["data"]}, block}, nil
			}
		}
	}
	return nil, ErrMalformed
}
func address(s string) bool {
	if len(s) != 42 {
		return false
	}
	_, e := Data(s)
	return e == nil
}
