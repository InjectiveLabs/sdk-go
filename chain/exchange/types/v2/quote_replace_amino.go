package v2

import "cosmossdk.io/math"

type quoteReplaceAmino struct {
	Quote            QuoteCancel                     `json:"quote"`
	MarketID         *quoteReplaceAminoValue[string] `json:"market_id,omitempty"`
	SubaccountID     *quoteReplaceAminoValue[string] `json:"subaccount_id,omitempty"`
	FeeRecipient     *quoteReplaceAminoValue[string] `json:"fee_recipient,omitempty"`
	Price            *math.LegacyDec                 `json:"price,omitempty"`
	Quantity         *math.LegacyDec                 `json:"quantity,omitempty"`
	CID              *quoteReplaceAminoValue[string] `json:"cid,omitempty"`
	OrderTypeUpdate  isQuoteReplace_OrderTypeUpdate
	Margin           *math.LegacyDec                `json:"margin,omitempty"`
	ExpirationBlock  *quoteReplaceAminoValue[int64] `json:"expiration_block,omitempty"`
	MaxMarkDeviation *math.LegacyDec                `json:"max_mark_deviation,omitempty"`
	MaxFeeRate       *math.LegacyDec                `json:"max_fee_rate,omitempty"`
}

// The SDK's descriptor-based Amino encoder emits protobuf wrappers as objects.
// A pointer to an empty object preserves an explicit empty string or zero.
type quoteReplaceAminoValue[T string | int64] struct {
	Value T `json:"value,omitempty"`
}

// MarshalAminoJSON encodes the scalar Go pointers as protobuf wrapper objects.
func (q QuoteReplace) MarshalAminoJSON() (quoteReplaceAmino, error) { //nolint:revive // Amino uses the private representation through reflection.
	return quoteReplaceAmino{
		Quote:            q.Quote,
		MarketID:         wrapQuoteReplaceAminoValue(q.MarketId),
		SubaccountID:     wrapQuoteReplaceAminoValue(q.SubaccountId),
		FeeRecipient:     wrapQuoteReplaceAminoValue(q.FeeRecipient),
		Price:            q.Price,
		Quantity:         q.Quantity,
		CID:              wrapQuoteReplaceAminoValue(q.Cid),
		OrderTypeUpdate:  q.OrderTypeUpdate,
		Margin:           q.Margin,
		ExpirationBlock:  wrapQuoteReplaceAminoValue(q.ExpirationBlock),
		MaxMarkDeviation: q.MaxMarkDeviation,
		MaxFeeRate:       q.MaxFeeRate,
	}, nil
}

// UnmarshalAminoJSON restores the scalar pointers and preserves field presence.
func (q *QuoteReplace) UnmarshalAminoJSON(repr quoteReplaceAmino) error {
	*q = QuoteReplace{
		Quote:            repr.Quote,
		MarketId:         repr.MarketID.unwrap(),
		SubaccountId:     repr.SubaccountID.unwrap(),
		FeeRecipient:     repr.FeeRecipient.unwrap(),
		Price:            repr.Price,
		Quantity:         repr.Quantity,
		Cid:              repr.CID.unwrap(),
		OrderTypeUpdate:  repr.OrderTypeUpdate,
		Margin:           repr.Margin,
		ExpirationBlock:  repr.ExpirationBlock.unwrap(),
		MaxMarkDeviation: repr.MaxMarkDeviation,
		MaxFeeRate:       repr.MaxFeeRate,
	}
	return nil
}

func wrapQuoteReplaceAminoValue[T string | int64](value *T) *quoteReplaceAminoValue[T] {
	if value == nil {
		return nil
	}
	return &quoteReplaceAminoValue[T]{Value: *value}
}

func (v *quoteReplaceAminoValue[T]) unwrap() *T {
	if v == nil {
		return nil
	}
	return &v.Value
}
