package v2

import (
	"math/big"

	"cosmossdk.io/math"

	"github.com/InjectiveLabs/sdk-go/chain/exchange/types"
	v1 "github.com/InjectiveLabs/sdk-go/chain/exchange/types"
)

func (p *DerivativePosition) Copy() *DerivativePosition {
	return &DerivativePosition{
		SubaccountId: p.SubaccountId,
		MarketId:     p.MarketId,
		Position:     p.Position.Copy(),
	}
}

func (m *PositionDelta) IsShort() bool { return !m.IsLong }

// NewPosition initializes a new position with a given cumulativeFundingEntry (should be nil for non-perpetual markets)
func NewPosition(isLong bool, cumulativeFundingEntry math.LegacyDec) *Position {
	position := &Position{
		IsLong:     isLong,
		Quantity:   math.LegacyZeroDec(),
		EntryPrice: math.LegacyZeroDec(),
		Margin:     math.LegacyZeroDec(),
	}
	if !cumulativeFundingEntry.IsNil() {
		position.CumulativeFundingEntry = cumulativeFundingEntry
	}
	return position
}

func (p *Position) IsShort() bool { return !p.IsLong }

func (p *Position) Copy() *Position {
	c := &Position{
		IsLong:   p.IsLong,
		Quantity: p.Quantity.Clone(),
	}
	if !p.EntryPrice.IsNil() {
		c.EntryPrice = p.EntryPrice.Clone()
	}
	if !p.Margin.IsNil() {
		c.Margin = p.Margin.Clone()
	}
	if !p.CumulativeFundingEntry.IsNil() {
		c.CumulativeFundingEntry = p.CumulativeFundingEntry.Clone()
	}
	return c
}

// GetEffectiveMarginRatio returns the effective margin ratio of the position, based on the input closing price.
// CONTRACT: position must already be funding-adjusted (if perpetual) and have positive quantity.
func (p *Position) GetEffectiveMarginRatio(closingPrice, closingFee math.LegacyDec) (marginRatio math.LegacyDec) {
	// nolint:all
	// marginRatio = (margin + quantity * PnlPerContract) / (closingPrice * quantity)
	effectiveMargin := p.Margin.Add(p.GetPayoutFromPnl(closingPrice, p.Quantity)).Sub(closingFee)
	return effectiveMargin.Quo(closingPrice.Mul(p.Quantity))
}

// ApplyProfitReductionForDerivatives reduces derivative PnL by an exact amount.
func (p *Position) ApplyProfitReductionForDerivatives(reductionAmount, settlementPrice math.LegacyDec) {
	if !reductionAmount.IsPositive() {
		return
	}

	payoutBefore := p.GetPayoutIfFullyClosing(settlementPrice, math.LegacyZeroDec()).Payout
	priceSpread := settlementPrice.Sub(p.EntryPrice).Abs()
	if reductionAmount.GT(p.Quantity.MulTruncate(priceSpread)) {
		// Rounded-up PnL can overflow the division or move entry past settlement.
		p.EntryPrice = settlementPrice
	} else {
		entryPriceDelta := reductionAmount.Quo(p.Quantity)
		if p.IsLong {
			p.EntryPrice = p.EntryPrice.Add(entryPriceDelta)
		} else {
			p.EntryPrice = p.EntryPrice.Sub(entryPriceDelta)
		}
	}

	payoutAfter := p.GetPayoutIfFullyClosing(settlementPrice, math.LegacyZeroDec()).Payout
	actualReduction := payoutBefore.Sub(payoutAfter)
	if actualReduction.LT(reductionAmount) {
		p.Margin = p.Margin.Sub(reductionAmount.Sub(actualReduction))
	} else if actualReduction.GT(reductionAmount) {
		p.Margin = p.Margin.Add(actualReduction.Sub(reductionAmount))
	}

	// Defensive zero-floor: callers should cap reductions before this trips.
	newPositionPayout := p.GetPayoutIfFullyClosing(settlementPrice, math.LegacyZeroDec()).Payout
	if newPositionPayout.IsNegative() {
		p.Margin = p.Margin.Add(newPositionPayout.Abs())
	}
}

// ApplyTotalPositionPayoutReduction reduces the fee-net settlement payout by
// first reducing positive PnL, then margin for the remaining amount.
func (p *Position) ApplyTotalPositionPayoutReduction(
	reductionAmount, settlementPrice, closingFeeRate math.LegacyDec,
) {
	if !reductionAmount.IsPositive() {
		return
	}

	positionPayout := p.GetPayoutIfFullyClosing(settlementPrice, closingFeeRate)
	if !positionPayout.Payout.IsPositive() {
		return
	}
	if reductionAmount.GT(positionPayout.Payout) {
		reductionAmount = positionPayout.Payout
	}

	pnlReduction := math.LegacyMinDec(reductionAmount, math.LegacyMaxDec(positionPayout.PnlNotional, math.LegacyZeroDec()))
	if pnlReduction.IsPositive() {
		p.ApplyProfitReductionForDerivatives(pnlReduction, settlementPrice)
	}

	remainingReduction := reductionAmount.Sub(pnlReduction)
	if remainingReduction.IsPositive() {
		p.Margin = p.Margin.Sub(remainingReduction)
	}

	// Defensive zero-floor: callers should cap payout reductions before this trips.
	newPositionPayout := p.GetPayoutIfFullyClosing(settlementPrice, closingFeeRate).Payout
	if newPositionPayout.IsNegative() {
		p.Margin = p.Margin.Add(newPositionPayout.Abs())
	}
}

// ApplyTotalPositionPayoutHaircut is the legacy proportional total-payout
// haircut path used by binary-options fallback settlement.
func (p *Position) ApplyTotalPositionPayoutHaircut(deficitAmount, totalPayouts, settlementPrice math.LegacyDec) {
	// To preserve precision, the division by totalPayouts is done last.
	p.EntryPrice = deficitAmount.Mul(settlementPrice.Sub(p.EntryPrice)).Quo(totalPayouts).Add(p.EntryPrice)

	// Defensive zero-floor: callers should cap haircuts before this trips.
	newPositionPayout := p.GetPayoutIfFullyClosing(settlementPrice, math.LegacyZeroDec()).Payout
	if newPositionPayout.IsNegative() {
		p.Margin = p.Margin.Add(newPositionPayout.Abs())
	}

	removedMargin := p.Margin.Mul(deficitAmount).Quo(totalPayouts)
	p.Margin = p.Margin.Sub(removedMargin)
}

func (p *Position) ClosePositionWithSettlePrice(settlementPrice, closingFeeRate math.LegacyDec) (
	payout, closeTradingFee math.LegacyDec, positionDelta *PositionDelta, pnl math.LegacyDec,
) {
	closingDirection := !p.IsLong
	fullyClosingQuantity := p.Quantity

	closeTradingFee = p.GetSettlementClosingFee(settlementPrice, closingFeeRate)
	positionDelta = &PositionDelta{
		IsLong:            closingDirection,
		ExecutionQuantity: fullyClosingQuantity,
		ExecutionMargin:   math.LegacyZeroDec(),
		ExecutionPrice:    settlementPrice,
	}

	// there should not be positions with 0 quantity
	if fullyClosingQuantity.IsZero() {
		return math.LegacyZeroDec(), closeTradingFee, positionDelta, math.LegacyZeroDec()
	}

	payout, _, _, pnl = p.ApplyPositionDelta(positionDelta, closeTradingFee)

	return payout, closeTradingFee, positionDelta, pnl
}

func (p *Position) ClosePositionWithoutPayouts() {
	p.IsLong = false
	p.EntryPrice = math.LegacyZeroDec()
	p.Quantity = math.LegacyZeroDec()
	p.Margin = math.LegacyZeroDec()
	p.CumulativeFundingEntry = math.LegacyZeroDec()
}

func (p *Position) ClosePositionByRefunding(closingFeeRate math.LegacyDec) (
	payout, closeTradingFee math.LegacyDec, positionDelta *PositionDelta, pnl math.LegacyDec,
) {
	return p.ClosePositionWithSettlePrice(p.EntryPrice, closingFeeRate)
}

func (p *Position) GetDirectionString() string {
	directionStr := "Long"
	if p.IsShort() {
		directionStr = "Short"
	}
	return directionStr
}

func (p *Position) CheckValidPositionToReduce(
	marketType v1.MarketType,
	reducePrice math.LegacyDec,
	isBuyOrder bool,
	tradeFeeRate math.LegacyDec,
	funding *PerpetualMarketFunding,
	orderMargin math.LegacyDec,
) error {
	if isBuyOrder == p.IsLong {
		return types.ErrInvalidReduceOnlyPositionDirection
	}

	if err := p.checkValidClosingPrice(reducePrice, tradeFeeRate, funding, orderMargin); err != nil {
		return err
	}

	return nil
}

func (p *Position) checkValidClosingPrice(
	closingPrice, tradeFeeRate math.LegacyDec, funding *PerpetualMarketFunding, orderMargin math.LegacyDec,
) error {
	bankruptcyPrice := p.GetBankruptcyPriceWithAddedMargin(funding, orderMargin)

	if p.IsLong {
		// For long positions, Price * (1 - TradeFeeRate) ≥ BankruptcyPrice must hold.
		feeMultiplier := math.LegacyOneDec().Sub(tradeFeeRate)
		if feeMultiplier.IsZero() {
			// At a 100% fee the close contributes zero price proceeds. Evaluate the
			// multiplication-form boundary directly instead of dividing by zero.
			if bankruptcyPrice.IsPositive() {
				return types.ErrPriceSurpassesBankruptcyPrice
			}
			return nil
		}
		// Above a 100% effective fee, a higher sell execution price can make the
		// close less solvent. This order-price check has no execution-price ceiling,
		// so it cannot safely admit that case.
		if feeMultiplier.IsNegative() {
			return types.ErrPriceSurpassesBankruptcyPrice
		}

		feeAdjustedBankruptcyPrice := bankruptcyPrice.Quo(feeMultiplier)

		if closingPrice.LT(feeAdjustedBankruptcyPrice) {
			return types.ErrPriceSurpassesBankruptcyPrice
		}
	} else {
		// For short positions, Price * (1 + TradeFeeRate) ≤ BankruptcyPrice must hold.
		feeMultiplier := math.LegacyOneDec().Add(tradeFeeRate)
		if feeMultiplier.IsZero() {
			// At a 100% rebate the fee-adjusted close price is zero. Evaluate the
			// multiplication-form boundary directly instead of dividing by zero.
			if bankruptcyPrice.IsNegative() {
				return types.ErrPriceSurpassesBankruptcyPrice
			}
			return nil
		}
		// Below a -100% effective fee, a lower buy execution price can make the
		// close less solvent. This order-price check has no execution-price floor,
		// so it cannot safely admit that case.
		if feeMultiplier.IsNegative() {
			return types.ErrPriceSurpassesBankruptcyPrice
		}

		feeAdjustedBankruptcyPrice := bankruptcyPrice.Quo(feeMultiplier)

		if closingPrice.GT(feeAdjustedBankruptcyPrice) {
			return types.ErrPriceSurpassesBankruptcyPrice
		}
	}
	return nil
}

func (p *Position) GetLiquidationMarketOrderWorstPrice(markPrice math.LegacyDec, funding *PerpetualMarketFunding) *math.LegacyDec {
	bankruptcyPrice := p.GetBankruptcyPrice(funding)
	hasNegativeEquity := (p.IsLong && markPrice.LT(bankruptcyPrice)) || (p.IsShort() && markPrice.GT(bankruptcyPrice))
	if hasNegativeEquity {
		return &markPrice
	}

	return &bankruptcyPrice
}

func (p *Position) GetBankruptcyPrice(funding *PerpetualMarketFunding) (bankruptcyPrice math.LegacyDec) {
	return p.GetLiquidationPrice(math.LegacyZeroDec(), funding)
}

func (p *Position) GetBankruptcyPriceWithAddedMargin(
	funding *PerpetualMarketFunding, addedMargin math.LegacyDec,
) (bankruptcyPrice math.LegacyDec) {
	return p.getLiquidationPriceWithAddedMargin(math.LegacyZeroDec(), funding, addedMargin)
}

func (p *Position) GetLiquidationPrice(maintenanceMarginRatio math.LegacyDec, funding *PerpetualMarketFunding) math.LegacyDec {
	return p.getLiquidationPriceWithAddedMargin(maintenanceMarginRatio, funding, math.LegacyZeroDec())
}

func (p *Position) getLiquidationPriceWithAddedMargin(
	maintenanceMarginRatio math.LegacyDec, funding *PerpetualMarketFunding, addedMargin math.LegacyDec,
) math.LegacyDec {
	adjustedUnitMargin := p.getFundingAdjustedUnitMarginWithAddedMargin(funding, addedMargin)

	// TODO include closing fee for reduce only ?

	var liquidationPrice math.LegacyDec
	if p.IsLong {
		// liquidation price = (entry price - unit margin) / (1 - maintenanceMarginRatio)
		liquidationPrice = p.EntryPrice.Sub(adjustedUnitMargin).Quo(math.LegacyOneDec().Sub(maintenanceMarginRatio))
	} else {
		// liquidation price = (entry price + unit margin) / (1 + maintenanceMarginRatio)
		liquidationPrice = p.EntryPrice.Add(adjustedUnitMargin).Quo(math.LegacyOneDec().Add(maintenanceMarginRatio))
	}
	return liquidationPrice
}

func (p *Position) GetEffectiveMargin(funding *PerpetualMarketFunding, closingPrice math.LegacyDec) math.LegacyDec {
	fundingAdjustedMargin := p.Margin
	if funding != nil {
		fundingAdjustedMargin = p.getFundingAdjustedMargin(funding)
	}
	pnlNotional := math.LegacyZeroDec()
	if !closingPrice.IsNil() {
		pnlNotional = p.GetPayoutFromPnl(closingPrice, p.Quantity)
	}
	effectiveMargin := fundingAdjustedMargin.Add(pnlNotional)
	return effectiveMargin
}

// ApplyFunding updates the position to account for any funding payment.
func (p *Position) ApplyFunding(funding *PerpetualMarketFunding) {
	if funding != nil {
		p.Margin = p.getFundingAdjustedMargin(funding)

		// update the cumulative funding entry to current
		p.CumulativeFundingEntry = funding.CumulativeFunding
	}
}

func (p *Position) getFundingAdjustedMargin(funding *PerpetualMarketFunding) math.LegacyDec {
	return p.getFundingAdjustedMarginWithAddedMargin(funding, math.LegacyZeroDec())
}

func (p *Position) getFundingAdjustedMarginWithAddedMargin(funding *PerpetualMarketFunding, addedMargin math.LegacyDec) math.LegacyDec {
	adjustedMargin := p.Margin.Add(addedMargin)

	// Compute the adjusted position margin for positions in perpetual markets
	if funding != nil {
		unrealizedFundingPayment := p.Quantity.Mul(funding.CumulativeFunding.Sub(p.CumulativeFundingEntry))

		// For longs, Margin -= Funding
		// For shorts, Margin += Funding
		if p.IsLong {
			adjustedMargin = adjustedMargin.Sub(unrealizedFundingPayment)
		} else {
			adjustedMargin = adjustedMargin.Add(unrealizedFundingPayment)
		}
	}

	return adjustedMargin
}

func (p *Position) getFundingAdjustedUnitMarginWithAddedMargin(funding *PerpetualMarketFunding, addedMargin math.LegacyDec) math.LegacyDec {
	adjustedMargin := p.getFundingAdjustedMarginWithAddedMargin(funding, addedMargin)

	// Unit Margin = PositionMargin / PositionQuantity
	fundingAdjustedUnitMargin := adjustedMargin.Quo(p.Quantity)
	return fundingAdjustedUnitMargin
}

func (p *Position) GetAverageWeightedEntryPrice(executionQuantity, executionPrice math.LegacyDec) math.LegacyDec {
	num := p.Quantity.Mul(p.EntryPrice).Add(executionQuantity.Mul(executionPrice))
	denom := p.Quantity.Add(executionQuantity)

	return num.Quo(denom)
}

func (p *Position) GetPayoutIfFullyClosing(closingPrice, closingFeeRate math.LegacyDec) *v1.PositionPayout {
	isProfitable := (p.IsLong && p.EntryPrice.LT(closingPrice)) || (!p.IsLong && p.EntryPrice.GT(closingPrice))

	fullyClosingQuantity := p.Quantity
	positionMargin := p.Margin

	closeTradingFee := p.GetSettlementClosingFee(closingPrice, closingFeeRate)
	payoutFromPnl := p.GetPayoutFromPnl(closingPrice, fullyClosingQuantity)
	pnlNotional := payoutFromPnl.Sub(closeTradingFee)
	payout := pnlNotional.Add(positionMargin)

	return &v1.PositionPayout{
		Payout:       payout,
		PnlNotional:  pnlNotional,
		IsProfitable: isProfitable,
	}
}

// GetSettlementClosingFee returns the closing fee charged when the whole
// position is closed at closingPrice. The fee is paid only from the
// position's own equity (margin plus PnL): a position that cannot cover it is
// charged what it has, so the fee is never funded by insurance, haircuts on
// other positions or the market balance.
func (p *Position) GetSettlementClosingFee(closingPrice, closingFeeRate math.LegacyDec) math.LegacyDec {
	fee := closingPrice.Mul(p.Quantity).Mul(closingFeeRate)
	if !fee.IsPositive() {
		return fee
	}
	// Margin plus PnL can exceed LegacyDec's range even when the fee-net payout
	// does not, so compare the equity as a raw integer. A capped fee is below
	// fee, so it is always representable.
	equityRaw := new(big.Int).Add(p.Margin.BigInt(), p.GetPayoutFromPnl(closingPrice, p.Quantity).BigInt())
	if equityRaw.Sign() <= 0 {
		return math.LegacyZeroDec()
	}
	if equityRaw.Cmp(fee.BigInt()) >= 0 {
		return fee
	}
	return math.LegacyNewDecFromBigIntWithPrec(equityRaw, math.LegacyPrecision)
}

func (p *Position) GetPayoutFromPnl(closingPrice, closingQuantity math.LegacyDec) math.LegacyDec {
	var pnlNotional math.LegacyDec

	if p.IsLong {
		// nolint:all
		// pnl = closingQuantity * (executionPrice - entryPrice)
		pnlNotional = closingQuantity.Mul(closingPrice.Sub(p.EntryPrice))
	} else {
		// nolint:all
		// pnl = -closingQuantity * (executionPrice - entryPrice)
		pnlNotional = closingQuantity.Mul(closingPrice.Sub(p.EntryPrice)).Neg()
	}

	return pnlNotional
}

// ApplySelfFundedClose reduces a funding-adjusted position without an order
// hold or a fee. It returns the released position margin plus realized PnL.
// A negative or unrepresentable payout leaves the position unchanged.
func (p *Position) ApplySelfFundedClose(price, quantity math.LegacyDec) (math.LegacyDec, error) {
	if p == nil || !types.SafeIsPositiveDec(p.Quantity) || !types.SafeIsPositiveDec(quantity) || quantity.GT(p.Quantity) {
		return math.LegacyDec{}, types.ErrInvalidQuantity
	}
	if !types.SafeIsPositiveDec(price) || p.EntryPrice.IsNil() || p.EntryPrice.IsNegative() || p.Margin.IsNil() {
		return math.LegacyDec{}, types.ErrInvalidState.Wrap("invalid position price or margin for self-funded close")
	}
	priceDelta := new(big.Int).Sub(price.BigInt(), p.EntryPrice.BigInt())
	if p.IsShort() {
		priceDelta.Neg(priceDelta)
	}
	pnl := roundLegacyDecQuotientToEven(new(big.Int).Mul(quantity.BigInt(), priceDelta), math.LegacyOneDec().BigInt())
	releasedMargin, remainingMargin := splitPositionMargin(p.Margin, p.Quantity, quantity)
	payout := math.LegacyNewDecFromBigIntWithPrec(pnl.Add(pnl, releasedMargin.BigInt()), math.LegacyPrecision)
	if payout.IsNegative() {
		return math.LegacyDec{}, types.ErrPriceSurpassesBankruptcyPrice
	}
	if !payout.IsInValidRange() {
		return math.LegacyDec{}, types.ErrInvalidState.Wrap("self-funded close payout exceeds the decimal range")
	}
	p.Quantity = p.Quantity.Sub(quantity)
	p.Margin = remainingMargin
	return payout, nil
}

func splitPositionMargin(totalMargin, totalQuantity, closingQuantity math.LegacyDec) (
	closingMargin, remainingMargin math.LegacyDec,
) {
	if totalQuantity.IsZero() || closingQuantity.IsZero() {
		return math.LegacyZeroDec(), totalMargin
	}

	if closingQuantity.Equal(totalQuantity) {
		return totalMargin, math.LegacyZeroDec()
	}

	remainingQuantity := totalQuantity.Sub(closingQuantity)
	remainingMarginRaw := proportionalPositionMarginRaw(totalMargin, remainingQuantity, totalQuantity)
	remainingMargin = math.LegacyNewDecFromBigIntWithPrec(remainingMarginRaw, math.LegacyPrecision)
	closingMargin = totalMargin.Sub(remainingMargin)

	return closingMargin, remainingMargin
}

// proportionalPositionMarginRaw reproduces LegacyDec's sequential
// totalMargin.Mul(remainingQuantity).Quo(totalQuantity) banker rounding without
// constructing the potentially overflowing multiplication result. The final
// proportional margin cannot exceed totalMargin in magnitude when the close is
// bounded by the live position quantity.
func proportionalPositionMarginRaw(
	totalMargin, remainingQuantity, totalQuantity math.LegacyDec,
) *big.Int {
	precision := math.LegacyOneDec().BigInt()
	mulRaw := roundLegacyDecQuotientToEven(
		new(big.Int).Mul(totalMargin.BigInt(), remainingQuantity.BigInt()),
		precision,
	)
	quoIntermediate := new(big.Int).Quo(
		new(big.Int).Mul(mulRaw, new(big.Int).Mul(precision, precision)),
		totalQuantity.BigInt(),
	)
	return roundLegacyDecQuotientToEven(quoIntermediate, precision)
}

func roundLegacyDecQuotientToEven(numerator, positiveDenominator *big.Int) *big.Int {
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(numerator, positiveDenominator, remainder)
	if remainder.Sign() == 0 {
		return quotient
	}

	twiceRemainder := new(big.Int).Lsh(new(big.Int).Abs(remainder), 1)
	switch twiceRemainder.Cmp(positiveDenominator) {
	case -1:
		return quotient
	case 0:
		if new(big.Int).Abs(quotient).Bit(0) == 0 {
			return quotient
		}
	}

	if numerator.Sign() < 0 {
		return quotient.Sub(quotient, big.NewInt(1))
	}
	return quotient.Add(quotient, big.NewInt(1))
}

// ApplyBankruptCloseWithoutPayouts closes up to closingQuantity at closingPrice with an explicit
// zero payout, while preserving the remaining position state.
func (p *Position) ApplyBankruptCloseWithoutPayouts(
	closingPrice, closingQuantity math.LegacyDec,
) (pnl math.LegacyDec, positionDelta *PositionDelta) {
	if p == nil {
		return math.LegacyZeroDec(), nil
	}

	if p.Quantity.IsZero() || closingQuantity.IsZero() {
		return math.LegacyZeroDec(), &PositionDelta{
			IsLong:            !p.IsLong,
			ExecutionQuantity: math.LegacyZeroDec(),
			ExecutionMargin:   math.LegacyZeroDec(),
			ExecutionPrice:    closingPrice,
		}
	}

	closingQuantity = math.LegacyMinDec(p.Quantity, closingQuantity)
	positionDelta = &PositionDelta{
		IsLong:            !p.IsLong,
		ExecutionQuantity: closingQuantity,
		ExecutionMargin:   math.LegacyZeroDec(),
		ExecutionPrice:    closingPrice,
	}

	pnl = p.GetPayoutFromPnl(closingPrice, closingQuantity)
	remainingMargin := p.Margin.Add(pnl)
	remainingQuantity := p.Quantity.Sub(closingQuantity)

	if remainingQuantity.IsZero() {
		p.ClosePositionWithoutPayouts()
		return pnl, positionDelta
	}

	p.Quantity = remainingQuantity
	p.Margin = remainingMargin

	return pnl, positionDelta
}

func (p *Position) ApplyPositionDelta(delta *PositionDelta, tradingFeeForReduceOnly math.LegacyDec) (
	payout, closeExecutionMargin, collateralizationMargin, pnl math.LegacyDec,
) {
	// No payouts or margin changes if the position delta is nil
	if delta == nil || p == nil {
		return math.LegacyZeroDec(), math.LegacyZeroDec(), math.LegacyZeroDec(), math.LegacyZeroDec()
	}

	if p.Quantity.IsZero() {
		p.IsLong = delta.IsLong
	}

	payout, closeExecutionMargin, collateralizationMargin = math.LegacyZeroDec(), math.LegacyZeroDec(), math.LegacyZeroDec()
	isNettingInSameDirection := (p.IsLong && delta.IsLong) || (p.IsShort() && delta.IsShort())

	if isNettingInSameDirection {
		p.EntryPrice = p.GetAverageWeightedEntryPrice(delta.ExecutionQuantity, delta.ExecutionPrice)
		p.Quantity = p.Quantity.Add(delta.ExecutionQuantity)
		p.Margin = p.Margin.Add(delta.ExecutionMargin)
		collateralizationMargin = delta.ExecutionMargin

		return payout, closeExecutionMargin, collateralizationMargin, math.LegacyZeroDec()
	}

	// netting in opposing direction
	closingQuantity := math.LegacyMinDec(p.Quantity, delta.ExecutionQuantity)
	if closingQuantity.Equal(delta.ExecutionQuantity) {
		// The entire submitted leg closes exposure, so all of its posted margin
		// is returned. Multiplying and dividing by the same quantity can round
		// that refund either above or below the actual execution margin.
		closeExecutionMargin = delta.ExecutionMargin.Clone()
	} else {
		closeExecutionMargin = delta.ExecutionMargin.Mul(closingQuantity).Quo(delta.ExecutionQuantity)
	}

	pnlNotional := p.GetPayoutFromPnl(delta.ExecutionPrice, closingQuantity)
	isReduceOnlyTrade := delta.ExecutionMargin.IsZero()

	if isReduceOnlyTrade {
		// deduct fees from PNL (position margin) for reduce-only orders

		// only use the closing trading fee for now
		pnlNotional = pnlNotional.Sub(tradingFeeForReduceOnly)
	}

	positionClosingMargin, remainingMargin := splitPositionMargin(p.Margin, p.Quantity, closingQuantity)
	payout = pnlNotional.Add(positionClosingMargin)

	// for netting opposite direction
	newPositionQuantity := p.Quantity.Sub(closingQuantity)
	p.Margin = remainingMargin
	p.Quantity = newPositionQuantity

	isFlippingPosition := delta.ExecutionQuantity.GT(closingQuantity)

	if isFlippingPosition {
		remainingExecutionQuantity := delta.ExecutionQuantity.Sub(closingQuantity)
		remainingExecutionMargin := delta.ExecutionMargin.Sub(closeExecutionMargin)

		newPositionDelta := &PositionDelta{
			IsLong:            !p.IsLong,
			ExecutionQuantity: remainingExecutionQuantity,
			ExecutionMargin:   remainingExecutionMargin,
			ExecutionPrice:    delta.ExecutionPrice,
		}

		// recurse
		_, _, collateralizationMargin, _ = p.ApplyPositionDelta(newPositionDelta, tradingFeeForReduceOnly)
	}

	return payout, closeExecutionMargin, collateralizationMargin, pnlNotional
}
