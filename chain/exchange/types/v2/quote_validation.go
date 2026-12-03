package v2

import (
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ethereum/go-ethereum/common"

	"github.com/InjectiveLabs/sdk-go/chain/exchange/types"
)

func (q *QuoteOrder) validateBasic(maker sdk.AccAddress) error {
	if _, err := ResolveDirectMakerQuoteSubaccount(maker, q.Order.OrderInfo.SubaccountId); err != nil {
		return err
	}
	if !types.IsHexHash(q.Order.MarketId) {
		return types.ErrMarketInvalid
	}
	if err := ValidateRFQQuoteExpirationBlock(q.Order.ExpirationBlock); err != nil {
		return err
	}
	if err := q.ValidateSidePriceAndQuantity(); err != nil {
		return err
	}
	if err := ValidateRFQMakerQuoteMargin(q.Order.Margin); err != nil {
		return err
	}
	if err := q.ValidateMetadata(); err != nil {
		return err
	}
	return validateRFQSellMarkDeviation(q.Order.OrderType, q.MaxMarkDeviation)
}

// ValidateAndResolveSubaccount validates a cancellation reference without looking up the quote.
func (c *QuoteCancel) ValidateAndResolveSubaccount(maker sdk.AccAddress) (common.Hash, error) {
	subaccountID, err := validateDirectRFQQuoteCancelScope(maker, c.SubaccountId, c.MarketId)
	if err != nil {
		return common.Hash{}, err
	}
	if !types.IsHexHash(c.QuoteHash) {
		return common.Hash{}, types.ErrOrderHashInvalid
	}
	return subaccountID, nil
}

// ValidateAndResolveSubaccount validates the scope of a cancel-all request.
func (c *QuoteCancelAll) ValidateAndResolveSubaccount(maker sdk.AccAddress) (common.Hash, error) {
	if c == nil {
		return common.Hash{}, types.ErrInvalidArgument
	}
	return validateDirectRFQQuoteCancelScope(maker, c.SubaccountId, c.MarketId)
}

// ValidateAndResolveSubaccount checks a replacement reference and any explicitly supplied terms.
func (q *QuoteReplace) ValidateAndResolveSubaccount(maker sdk.AccAddress) (common.Hash, error) {
	if q == nil {
		return common.Hash{}, types.ErrInvalidArgument
	}
	subaccountID, err := q.Quote.ValidateAndResolveSubaccount(maker)
	if err != nil {
		return common.Hash{}, err
	}
	if market := q.MarketId; market != nil &&
		(!types.IsHexHash(*market) || common.HexToHash(*market) != common.HexToHash(q.Quote.MarketId)) {
		return common.Hash{}, types.ErrMarketInvalid.Wrap("RFQ replacement must keep the original market")
	}
	if subaccount := q.SubaccountId; subaccount != nil {
		proposed, err := ResolveDirectMakerQuoteSubaccount(maker, *subaccount)
		if err != nil {
			return common.Hash{}, err
		}
		if proposed != subaccountID {
			return common.Hash{}, types.ErrBadSubaccountID.Wrap("RFQ replacement must keep the original subaccount")
		}
	}
	if side, present := q.OrderTypeUpdate.(*QuoteReplace_OrderType); present && (side == nil || !side.OrderType.IsQuote()) {
		return common.Hash{}, types.ErrUnrecognizedOrderType
	}
	if q.Price != nil {
		if err := validateRFQPrice(*q.Price); err != nil {
			return common.Hash{}, err
		}
	}
	if q.Quantity != nil {
		if err := validateRFQQuantity(*q.Quantity); err != nil {
			return common.Hash{}, err
		}
	}
	if q.Margin != nil {
		if err := ValidateRFQMakerQuoteMargin(*q.Margin); err != nil {
			return common.Hash{}, err
		}
	}
	if q.ExpirationBlock != nil {
		if err := ValidateRFQQuoteExpirationBlock(*q.ExpirationBlock); err != nil {
			return common.Hash{}, err
		}
	}
	if q.MaxMarkDeviation != nil {
		if err := validateRFQMaxMarkDeviation(*q.MaxMarkDeviation); err != nil {
			return common.Hash{}, err
		}
		if err := validateRFQSellMarkDeviation(q.GetOrderType(), *q.MaxMarkDeviation); err != nil {
			return common.Hash{}, err
		}
	}
	if q.MaxFeeRate != nil {
		if q.MaxFeeRate.IsNil() {
			return common.Hash{}, types.ErrInvalidArgument.Wrap("max_fee_rate must be initialized when present")
		}
		if err := validateRFQFeeRateCap(*q.MaxFeeRate); err != nil {
			return common.Hash{}, err
		}
	}
	// An empty value cannot be told apart from a field appended to an already
	// signed Legacy Amino JSON transaction, so a replacement cannot clear these.
	var info OrderInfo
	if q.Cid != nil {
		if *q.Cid == "" {
			return common.Hash{}, types.ErrInvalidArgument.Wrap("cid must not be empty when present")
		}
		info.Cid = *q.Cid
	}
	if q.FeeRecipient != nil {
		if *q.FeeRecipient == "" {
			return common.Hash{}, types.ErrInvalidArgument.Wrap("fee_recipient must not be empty when present")
		}
		info.FeeRecipient = *q.FeeRecipient
	}
	return subaccountID, info.validateRFQMetadata()
}

func validateDirectRFQQuoteCancelScope(maker sdk.AccAddress, subaccount, market string) (common.Hash, error) {
	subaccountID, err := ResolveDirectMakerQuoteSubaccount(maker, subaccount)
	if err != nil {
		return common.Hash{}, err
	}
	if !types.IsHexHash(market) {
		return common.Hash{}, types.ErrMarketInvalid
	}
	return subaccountID, nil
}

// ResolveDirectMakerQuoteSubaccount resolves a subaccount owned by the maker
// and requires a non-default subaccount.
func ResolveDirectMakerQuoteSubaccount(maker sdk.AccAddress, rawSubaccountID string) (common.Hash, error) {
	subaccountID, err := resolveOwnedRFQSubaccount(maker, rawSubaccountID, "direct maker quote")
	if err != nil {
		return common.Hash{}, err
	}
	if types.IsDefaultSubaccountID(subaccountID) {
		return common.Hash{}, types.ErrBadSubaccountID.Wrap("direct maker quote requires a non-default subaccount")
	}
	return subaccountID, nil
}

func resolveOwnedRFQSubaccount(owner sdk.AccAddress, rawSubaccountID, purpose string) (common.Hash, error) {
	// Cap the slice so appending the nonce cannot overwrite the caller's backing array.
	owner = owner[:len(owner):len(owner)]
	subaccountID, err := types.GetSubaccountIDOrDeriveFromNonce(owner, rawSubaccountID)
	if err != nil {
		return common.Hash{}, types.ErrBadSubaccountID.Wrapf("invalid subaccount ID for %s", purpose)
	}
	if !types.SubaccountIDToSdkAddress(subaccountID).Equals(owner) {
		return common.Hash{}, types.ErrBadSubaccountID.Wrapf("%s subaccount belongs to another account", purpose)
	}
	return subaccountID, nil
}

// ValidateRFQTakeTerms checks the market ID and stateless order terms of a direct take.
func (o *DerivativeOrder) ValidateRFQTakeTerms(minFillQuantity math.LegacyDec) error {
	if o == nil || !types.IsHexHash(o.MarketId) {
		return types.ErrMarketInvalid
	}
	if o.OrderType != OrderType_BUY && o.OrderType != OrderType_SELL {
		return types.ErrUnrecognizedOrderType
	}
	if o.TriggerPrice != nil {
		return types.ErrInvalidTriggerPrice
	}
	info := &o.OrderInfo
	if err := validateRFQPriceAndQuantity(info.Price, info.Quantity); err != nil {
		return err
	}
	if minFillQuantity.IsNil() || minFillQuantity.IsNegative() || minFillQuantity.GT(info.Quantity) {
		return types.ErrInvalidQuantity.Wrap("RFQ minimum fill must be between zero and the taker quantity")
	}
	return ValidateRFQTakeMargin(o.Margin)
}

// IsRFQCapSet reports whether an RFQ cap applies. Nil and zero leave it unset.
func IsRFQCapSet(capValue math.LegacyDec) bool {
	return !capValue.IsNil() && !capValue.IsZero()
}

// ValidateRFQTakeCaps checks the optional fee-rate and funds caps on a direct take.
func ValidateRFQTakeCaps(maxFeeRate, maxTotalTakerFunds math.LegacyDec) error {
	if err := validateRFQFeeRateCap(maxFeeRate); err != nil {
		return err
	}
	if IsRFQCapSet(maxTotalTakerFunds) && maxTotalTakerFunds.IsNegative() {
		return types.ErrInvalidArgument.Wrap("max_total_taker_funds must be nonnegative")
	}
	return nil
}

func validateRFQFeeRateCap(maxFeeRate math.LegacyDec) error {
	if !IsRFQCapSet(maxFeeRate) {
		return nil
	}
	if err := types.ValidateFee(maxFeeRate); err != nil {
		return types.ErrInvalidArgument.Wrapf("invalid max_fee_rate: %v", err)
	}
	return nil
}

// ValidateRFQTakeMargin checks the absolute bounds on a take's margin.
// Zero margin marks a reduce-only take.
func ValidateRFQTakeMargin(margin math.LegacyDec) error {
	if !types.SafeIsNonNegativeDec(margin) {
		return types.ErrInsufficientMargin.Wrap("RFQ take margin must be nonnegative")
	}
	if margin.GT(types.MaxOrderMargin) {
		return types.ErrTooMuchOrderMargin.Wrap(margin.String())
	}
	return nil
}

// ValidateRFQQuoteExpirationBlock checks the absolute expiration height. The
// keeper checks it against the current block height and RFQ parameters.
func ValidateRFQQuoteExpirationBlock(expirationBlock int64) error {
	if expirationBlock <= 0 {
		return types.ErrInvalidExpirationBlock.Wrap("expiration block must be positive")
	}
	return nil
}

// ValidateSidePriceAndQuantity checks quote terms that do not depend on a market.
func (q *QuoteOrder) ValidateSidePriceAndQuantity() error {
	if !q.Order.OrderType.IsQuote() {
		return types.ErrUnrecognizedOrderType
	}
	return validateRFQPriceAndQuantity(q.Order.OrderInfo.Price, q.Order.OrderInfo.Quantity)
}

func validateRFQPriceAndQuantity(price, quantity math.LegacyDec) error {
	if err := validateRFQPrice(price); err != nil {
		return err
	}
	return validateRFQQuantity(quantity)
}

func validateRFQPrice(price math.LegacyDec) error {
	if !types.SafeIsPositiveDec(price) || price.GT(types.MaxOrderPrice) {
		return types.ErrInvalidPrice
	}
	return nil
}

func validateRFQQuantity(quantity math.LegacyDec) error {
	if !types.SafeIsPositiveDec(quantity) || quantity.GT(types.MaxOrderQuantity) {
		return types.ErrInvalidQuantity
	}
	return nil
}

// ValidateRFQMakerQuoteMargin checks quote margin bounds and accepts zero for
// a reduce-only quote.
func ValidateRFQMakerQuoteMargin(margin math.LegacyDec) error {
	if !types.SafeIsNonNegativeDec(margin) {
		return types.ErrInsufficientMargin.Wrap("RFQ quote margin must be nonnegative")
	}
	if margin.IsZero() {
		return nil
	}
	return ValidateRFQQuoteMargin(margin)
}

// ValidateRFQQuoteMargin checks the bounds on a positive quote margin.
func ValidateRFQQuoteMargin(margin math.LegacyDec) error {
	if !types.SafeIsPositiveDec(margin) {
		return types.ErrInsufficientMargin.Wrap("RFQ quote margin must be positive")
	}
	if margin.GT(types.MaxOrderMargin) {
		return types.ErrTooMuchOrderMargin.Wrap(margin.String())
	}
	return nil
}

// ValidateMetadata checks the metadata, mark deviation, and fee-rate cap for a direct quote.
func (q *QuoteOrder) ValidateMetadata() error {
	if q.Order.TriggerPrice != nil {
		return types.ErrInvalidTriggerPrice.Wrap("direct RFQ quotes cannot set a trigger price")
	}
	if err := validateRFQMaxMarkDeviation(q.MaxMarkDeviation); err != nil {
		return err
	}
	if err := validateRFQFeeRateCap(q.MaxFeeRate); err != nil {
		return err
	}
	return q.Order.OrderInfo.validateRFQMetadata()
}

func validateRFQMaxMarkDeviation(deviation math.LegacyDec) error {
	if deviation.IsNil() || deviation.IsNegative() || !deviation.IsInValidRange() {
		return types.ErrInvalidArgument.Wrap("max mark deviation must be initialized, nonnegative, and within the decimal range")
	}
	return nil
}

func validateRFQSellMarkDeviation(side OrderType, deviation math.LegacyDec) error {
	if side == OrderType_SELL_QUOTE && deviation.GTE(math.LegacyOneDec()) {
		return types.ErrInvalidArgument.Wrap("sell RFQ quote max mark deviation must be below one")
	}
	return nil
}

func (info *OrderInfo) validateRFQMetadata() error {
	if !types.IsValidCid(info.Cid) {
		return types.ErrInvalidCid.Wrap(info.Cid)
	}
	if info.FeeRecipient != "" {
		if _, err := sdk.AccAddressFromBech32(info.FeeRecipient); err != nil {
			return sdkerrors.ErrInvalidAddress.Wrap(info.FeeRecipient)
		}
	}
	return nil
}
