package v2

import (
	"slices"
	"strings"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// IsMakerAllowed reports whether the account is in the native RFQ maker allowlist.
func (params QuoteParams) IsMakerAllowed(maker sdk.AccAddress) bool {
	makerAddress := maker.String()
	return slices.ContainsFunc(params.MakerAllowlist, func(entry string) bool {
		if entry == makerAddress {
			return true
		}
		if !strings.EqualFold(entry, makerAddress) {
			return false
		}
		addr, err := sdk.AccAddressFromBech32(entry)
		return err == nil && addr.Equals(maker)
	})
}
