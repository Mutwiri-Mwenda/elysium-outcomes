package hyperliquid

import (
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"strings"
)

// BuilderProposal is disclosure/preparation only. Caps are expressed in native
// tenths of a basis point. No proposal is inserted into a signed order yet.
type BuilderProposal struct {
	Network           hip4.Network `json:"network"`
	Builder           hip4.Address `json:"builder"`
	RequestedTenthsBP uint64       `json:"requestedTenthsBP"`
	UserCapTenthsBP   uint64       `json:"userCapTenthsBP"`
}

func (p BuilderProposal) ValidatePreview() error {
	if p.Network != hip4.Testnet || p.Builder.Validate() != nil || string(p.Builder) != strings.ToLower(string(p.Builder)) || p.Builder == "0x0000000000000000000000000000000000000000" || p.RequestedTenthsBP > p.UserCapTenthsBP {
		return ErrAuthorization
	}
	return nil
}
func (p BuilderProposal) Enabled() bool { return false }
