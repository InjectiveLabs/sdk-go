package v2

import (
	"cosmossdk.io/errors"
	"cosmossdk.io/x/tx/signing/aminojson"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ethereum/go-ethereum/common"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/InjectiveLabs/sdk-go/chain/exchange/types"
)

const TypeMsgSettleQuotes = "settleQuotes"

var _ sdk.LegacyMsg = &MsgSettleQuotes{}

func (MsgSettleQuotes) Route() string { return RouterKey }

func (MsgSettleQuotes) Type() string { return TypeMsgSettleQuotes }

func (msg *MsgSettleQuotes) GetSigners() []sdk.AccAddress {
	addr, _ := sdk.AccAddressFromBech32(msg.Sender)
	return []sdk.AccAddress{addr}
}

func (msg *MsgSettleQuotes) GetSignBytes() []byte {
	payload, err := msg.Marshal()
	if err != nil {
		return nil
	}
	// Match the legacy transaction sign mode's descriptor encoding of the
	// existing DerivativeOrder and its custom decimal fields.
	encoder := aminojson.NewEncoder(aminojson.EncoderOptions{})
	signBytes, err := encoder.Marshal(&anypb.Any{TypeUrl: sdk.MsgTypeURL(msg), Value: payload})
	if err != nil {
		return nil
	}
	return signBytes
}

func (msg *MsgSettleQuotes) ValidateBasic() error {
	if err := types.ValidateAddress(msg.Sender); err != nil {
		return sdkerrors.ErrInvalidAddress.Wrapf("invalid sender address: %v", err)
	}
	if err := msg.Order.ValidateRFQTakeTerms(msg.MinFillQuantity); err != nil {
		return err
	}
	if msg.Order.ExpirationBlock != 0 {
		return types.ErrInvalidExpirationBlock.Wrap("RFQ take cannot set an expiration block")
	}
	if err := msg.Order.OrderInfo.validateRFQMetadata(); err != nil {
		return err
	}
	if !types.IsHexHash(msg.Order.OrderInfo.SubaccountId) {
		return types.ErrBadSubaccountID.Wrap("RFQ settlement requires a full taker subaccount ID")
	}
	if !types.SafeIsNonNegativeDec(msg.MaxFeeRate) || !types.SafeIsNonNegativeDec(msg.MaxTotalTakerFunds) {
		return types.ErrInvalidArgument.Wrap("RFQ taker caps must be nonnegative")
	}
	if len(msg.RequestId) != common.HashLength {
		return sdkerrors.ErrInvalidRequest.Wrapf("RFQ settlement request ID must be %d bytes", common.HashLength)
	}
	if len(msg.Quotes) == 0 || uint64(len(msg.Quotes)) > uint64(MaxRFQCandidatesPerSettlement) {
		return types.ErrRFQQuoteLimitReached.Wrapf("RFQ settlement requires between 1 and %d quotes", MaxRFQCandidatesPerSettlement)
	}
	for i := range msg.Quotes {
		if err := msg.Quotes[i].validateBasic(); err != nil {
			return errors.Wrapf(err, "quote %d", i)
		}
	}
	return nil
}

func (quote *SettleQuote) validateBasic() error {
	switch {
	case !types.IsHexHash(quote.SubaccountId):
		return types.ErrBadSubaccountID.Wrap("RFQ settlement requires a full maker subaccount ID")
	case !types.SafeIsPositiveDec(quote.Price):
		return types.ErrInvalidPrice
	case !types.SafeIsPositiveDec(quote.Quantity):
		return types.ErrInvalidQuantity
	case !types.SafeIsNonNegativeDec(quote.Margin):
		return types.ErrInsufficientMargin.Wrap("RFQ quote margin must be nonnegative")
	case !types.SafeIsNonNegativeDec(quote.MinFillQuantity):
		return types.ErrInvalidQuantity.Wrap("RFQ quote minimum fill must be nonnegative")
	default:
		return nil
	}
}
