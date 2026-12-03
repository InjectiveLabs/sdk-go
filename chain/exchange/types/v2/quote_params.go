package v2

import (
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ethereum/go-ethereum/common"

	"github.com/InjectiveLabs/sdk-go/chain/exchange/types"
)

// DefaultMaxOpenQuotesPerSubaccountMarket is the fallback when no limit is configured.
const DefaultMaxOpenQuotesPerSubaccountMarket uint32 = 100

// MaxRFQQuotePruneVisitsPerBlock bounds BeginBlock visits across the RFQ prune queues.
const MaxRFQQuotePruneVisitsPerBlock uint32 = 1_000

// MaxRFQCandidatesPerSettlement bounds the quotes one take may visit.
const MaxRFQCandidatesPerSettlement uint32 = 200

const maxSettleQuotesCallers = 20

const maxRFQFeeRatePercent = 5

var maxRFQLaneGasShare = math.LegacyNewDecWithPrec(85, 2)

// EffectiveRFQLaneGasShare uses the POC share of 5% when no positive share is set.
// A share remains available for cancellation while new RFQ trading is disabled.
func (params QuoteParams) EffectiveRFQLaneGasShare() math.LegacyDec {
	share := params.RfqLaneGasShare
	if share.IsNil() || !share.IsPositive() {
		return math.LegacyNewDecWithPrec(5, 2)
	}
	return math.LegacyMinDec(share, maxRFQLaneGasShare).Clone()
}

// Validate checks the parameters used by resting RFQ quotes and quote settlement.
func (params QuoteParams) Validate() error {
	if err := validateRFQMaxMarkDeviation(params.MaxMarkDeviationCap); err != nil {
		return err
	}
	if err := types.ValidateFee(params.MakerFeeRate); err != nil {
		return types.ErrInvalidArgument.Wrapf("invalid RFQ maker fee rate: %v", err)
	}
	if err := types.ValidateFee(params.TakerFeeRate); err != nil {
		return types.ErrInvalidArgument.Wrapf("invalid RFQ taker fee rate: %v", err)
	}
	maxFeeRate := math.LegacyNewDecWithPrec(maxRFQFeeRatePercent, 2)
	if params.MakerFeeRate.GT(maxFeeRate) {
		return types.ErrInvalidArgument.Wrapf("RFQ maker fee rate exceeds the maximum %s", maxFeeRate)
	}
	if params.TakerFeeRate.GT(maxFeeRate) {
		return types.ErrInvalidArgument.Wrapf("RFQ taker fee rate exceeds the maximum %s", maxFeeRate)
	}
	if share := params.RfqLaneGasShare; !share.IsNil() && (share.IsNegative() || share.GT(maxRFQLaneGasShare)) {
		return types.ErrInvalidArgument.Wrap("RFQ lane gas share must be between zero and 0.85")
	}
	if params.RfqFeeRecipient != "" || params.MakerFeeRate.IsPositive() || params.TakerFeeRate.IsPositive() {
		addr, err := sdk.AccAddressFromBech32(params.RfqFeeRecipient)
		if err != nil || len(addr) != common.AddressLength || types.SdkAddressToSubaccountID(addr) == (common.Hash{}) {
			return sdkerrors.ErrInvalidAddress.Wrap("invalid RFQ fee wallet")
		}
	}
	if params.Enabled {
		switch {
		case params.MaxMarkAge == 0:
			return types.ErrInvalidArgument.Wrap("enabled RFQ requires a positive maximum mark age")
		case params.MaxQuoteLifetimeBlocks < params.ActivationDelayBlocks:
			return types.ErrInvalidArgument.Wrap("RFQ quote lifetime must cover the activation delay")
		case params.MaxCandidatesPerSettlement == 0:
			return types.ErrInvalidArgument.Wrap("enabled RFQ requires a positive maximum candidates per settlement")
		case !params.MaxMarkDeviationCap.IsPositive():
			return types.ErrInvalidArgument.Wrap("enabled RFQ requires a positive maximum mark deviation cap")
		case params.MaxOpenQuotesPerSubaccountMarket == 0:
			return types.ErrInvalidArgument.Wrap("enabled RFQ requires a positive maximum open quotes per subaccount and market")
		case params.MaxQuotesPerMaker == 0:
			return types.ErrInvalidArgument.Wrap("enabled RFQ requires a positive maximum quotes per maker")
		case len(params.MakerAllowlist) == 0:
			return types.ErrInvalidArgument.Wrap("enabled RFQ requires a non-empty maker allowlist")
		case uint64(len(params.MakerAllowlist))*uint64(MaxRFQQuoteUpdateOperations) > uint64(MaxRFQQuoteActivationsPerBlock):
			return types.ErrInvalidArgument.Wrap("RFQ maker allowlist exceeds the per-block replacement activation budget")
		}
	}
	if params.MaxQuotePrunesPerBlock > MaxRFQQuotePruneVisitsPerBlock {
		return types.ErrInvalidArgument.Wrapf("RFQ prune budget exceeds %d visits per block", MaxRFQQuotePruneVisitsPerBlock)
	}

	if params.MaxCandidatesPerSettlement > MaxRFQCandidatesPerSettlement {
		return types.ErrInvalidArgument.Wrapf("RFQ candidates per settlement exceed %d", MaxRFQCandidatesPerSettlement)
	}

	makers := make(map[string]struct{}, len(params.MakerAllowlist))
	for _, maker := range params.MakerAllowlist {
		addr, err := sdk.AccAddressFromBech32(maker)
		if err != nil || len(addr) != common.AddressLength {
			return sdkerrors.ErrInvalidAddress.Wrapf("invalid RFQ maker: %s", maker)
		}
		if _, exists := makers[string(addr)]; exists {
			return types.ErrInvalidArgument.Wrapf("duplicate RFQ maker: %s", maker)
		}
		makers[string(addr)] = struct{}{}
	}

	if params.SettleQuotesEnabled {
		switch {
		case params.MaxMarkAge == 0:
			return types.ErrInvalidArgument.Wrap("enabled quote settlement requires a positive maximum mark age")
		case params.MaxCandidatesPerSettlement == 0:
			return types.ErrInvalidArgument.Wrap("enabled quote settlement requires a positive maximum candidates per settlement")
		case !params.MaxMarkDeviationCap.IsPositive():
			return types.ErrInvalidArgument.Wrap("enabled quote settlement requires a positive maximum mark deviation cap")
		}
	}
	if len(params.SettleQuotesCallers) > maxSettleQuotesCallers {
		return types.ErrInvalidArgument.Wrapf("quote settlement caller list exceeds %d addresses", maxSettleQuotesCallers)
	}
	callers := make(map[string]struct{}, len(params.SettleQuotesCallers))
	for _, caller := range params.SettleQuotesCallers {
		addr, err := sdk.AccAddressFromBech32(caller)
		if err != nil || len(addr) != common.AddressLength {
			return sdkerrors.ErrInvalidAddress.Wrapf("invalid quote settlement caller %q", caller)
		}
		if _, exists := callers[string(addr)]; exists {
			return types.ErrInvalidArgument.Wrapf("duplicate quote settlement caller %q", caller)
		}
		callers[string(addr)] = struct{}{}
	}
	return nil
}
