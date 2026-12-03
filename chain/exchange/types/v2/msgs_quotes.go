package v2

import (
	"cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ethereum/go-ethereum/common"

	"github.com/InjectiveLabs/sdk-go/chain/exchange/types"
)

const (
	TypeMsgUpdateQuotes      = "updateQuotes"
	TypeMsgTakeQuotes        = "takeQuotes"
	TypeMsgRequestQuotes     = "requestQuotes"
	TypeMsgRespondQuote      = "respondQuote"
	TypeMsgUpdateQuoteParams = "updateQuoteParams"
)

// MaxRFQQuoteUpdateOperations bounds the combined size of the four update lists.
const MaxRFQQuoteUpdateOperations = 100

var (
	_ sdk.Msg = &MsgUpdateQuotes{}
	_ sdk.Msg = &MsgTakeQuotes{}
	_ sdk.Msg = &MsgRequestQuotes{}
	_ sdk.Msg = &MsgRespondQuote{}
	_ sdk.Msg = &MsgUpdateQuoteParams{}
)

// validateQuoteMessageSender keeps the remaining draft RFQ messages closed.
func validateQuoteMessageSender(sender string) error {
	if err := types.ValidateAddress(sender); err != nil {
		return errors.Wrap(err, "invalid sender address")
	}

	return sdkerrors.ErrNotSupported.Wrap("native RFQ is not implemented")
}

func (MsgUpdateQuotes) Route() string { return RouterKey }

func (MsgUpdateQuotes) Type() string { return TypeMsgUpdateQuotes }

func (msg MsgUpdateQuotes) ValidateBasic() error {
	_, err := msg.ValidateAndResolveMaker()
	return err
}

// ValidateAndResolveMaker validates all update entries and resolves their signer.
func (msg *MsgUpdateQuotes) ValidateAndResolveMaker() (sdk.AccAddress, error) {
	if msg == nil {
		return nil, sdkerrors.ErrInvalidRequest.Wrap("missing native RFQ quote update")
	}
	maker, err := sdk.AccAddressFromBech32(msg.Sender)
	if err != nil {
		return nil, errors.Wrap(err, "invalid sender address")
	}
	count := len(msg.CancelAll) + len(msg.Cancel) + len(msg.Create) + len(msg.Replace)
	if count == 0 {
		return nil, sdkerrors.ErrNotSupported.Wrap("native RFQ quote update requires at least one operation")
	}
	if count > MaxRFQQuoteUpdateOperations {
		return nil, types.ErrRFQQuoteLimitReached.Wrapf("native RFQ quote update exceeds %d operations", MaxRFQQuoteUpdateOperations)
	}
	for _, cancel := range msg.CancelAll {
		if cancel == nil {
			return nil, sdkerrors.ErrInvalidRequest.Wrap("missing native RFQ cancel-all scope")
		}
		if _, err := cancel.ValidateAndResolveSubaccount(maker); err != nil {
			return nil, err
		}
	}
	for _, cancel := range msg.Cancel {
		if cancel == nil {
			return nil, sdkerrors.ErrInvalidRequest.Wrap("missing native RFQ quote to cancel")
		}
		if _, err := cancel.ValidateAndResolveSubaccount(maker); err != nil {
			return nil, err
		}
	}
	for _, quote := range msg.Create {
		if quote == nil {
			return nil, sdkerrors.ErrInvalidRequest.Wrap("missing native RFQ quote to create")
		}
		if err := quote.validateBasic(maker); err != nil {
			return nil, err
		}
	}
	for _, replacement := range msg.Replace {
		if replacement == nil {
			return nil, sdkerrors.ErrInvalidRequest.Wrap("missing native RFQ quote to replace")
		}
		if _, err := replacement.ValidateAndResolveSubaccount(maker); err != nil {
			return nil, err
		}
	}
	return maker, nil
}

// IsCancelOnly reports whether the update contains only cancellation operations.
func (msg *MsgUpdateQuotes) IsCancelOnly() bool {
	return msg != nil && len(msg.CancelAll)+len(msg.Cancel) > 0 && len(msg.Create) == 0 && len(msg.Replace) == 0
}

func (msg *MsgUpdateQuotes) GetSignBytes() []byte {
	return sdk.MustSortJSON(ModuleCdc.MustMarshalJSON(msg))
}

func (msg MsgUpdateQuotes) GetSigners() []sdk.AccAddress {
	addr, _ := sdk.AccAddressFromBech32(msg.Sender)
	return []sdk.AccAddress{addr}
}

func (MsgTakeQuotes) Route() string { return RouterKey }

func (MsgTakeQuotes) Type() string { return TypeMsgTakeQuotes }

func (msg MsgTakeQuotes) ValidateBasic() error {
	_, err := msg.ValidateAndResolveSubaccount()
	return err
}

// ValidateAndResolveSubaccount checks the direct take terms and resolves the
// signer's subaccount.
func (msg *MsgTakeQuotes) ValidateAndResolveSubaccount() (common.Hash, error) {
	if msg == nil {
		return common.Hash{}, sdkerrors.ErrInvalidRequest.Wrap("missing native RFQ take")
	}
	taker, err := sdk.AccAddressFromBech32(msg.Sender)
	if err != nil {
		return common.Hash{}, errors.Wrap(err, "invalid sender address")
	}
	if err := msg.Order.ValidateRFQTakeTerms(msg.MinFillQuantity); err != nil {
		return common.Hash{}, err
	}
	if err := ValidateRFQTakeCaps(msg.MaxFeeRate, msg.MaxTotalTakerFunds); err != nil {
		return common.Hash{}, err
	}
	if msg.Order.ExpirationBlock != 0 {
		return common.Hash{}, types.ErrInvalidExpirationBlock.Wrap("RFQ take cannot set an expiration block")
	}
	if err := msg.Order.OrderInfo.validateRFQMetadata(); err != nil {
		return common.Hash{}, err
	}
	return resolveOwnedRFQSubaccount(taker, msg.Order.OrderInfo.SubaccountId, "RFQ take")
}

func (msg *MsgTakeQuotes) GetSignBytes() []byte {
	return sdk.MustSortJSON(ModuleCdc.MustMarshalJSON(msg))
}

func (msg MsgTakeQuotes) GetSigners() []sdk.AccAddress {
	addr, _ := sdk.AccAddressFromBech32(msg.Sender)
	return []sdk.AccAddress{addr}
}

func (MsgRequestQuotes) Route() string { return RouterKey }

func (MsgRequestQuotes) Type() string { return TypeMsgRequestQuotes }

func (msg MsgRequestQuotes) ValidateBasic() error {
	return validateQuoteMessageSender(msg.Sender)
}

func (msg *MsgRequestQuotes) GetSignBytes() []byte {
	return sdk.MustSortJSON(ModuleCdc.MustMarshalJSON(msg))
}

func (msg MsgRequestQuotes) GetSigners() []sdk.AccAddress {
	addr, _ := sdk.AccAddressFromBech32(msg.Sender)
	return []sdk.AccAddress{addr}
}

func (MsgRespondQuote) Route() string { return RouterKey }

func (MsgRespondQuote) Type() string { return TypeMsgRespondQuote }

func (msg MsgRespondQuote) ValidateBasic() error {
	return validateQuoteMessageSender(msg.Sender)
}

func (msg *MsgRespondQuote) GetSignBytes() []byte {
	return sdk.MustSortJSON(ModuleCdc.MustMarshalJSON(msg))
}

func (msg MsgRespondQuote) GetSigners() []sdk.AccAddress {
	addr, _ := sdk.AccAddressFromBech32(msg.Sender)
	return []sdk.AccAddress{addr}
}

func (MsgUpdateQuoteParams) Route() string { return RouterKey }

func (MsgUpdateQuoteParams) Type() string { return TypeMsgUpdateQuoteParams }

func (msg MsgUpdateQuoteParams) ValidateBasic() error {
	if err := types.ValidateAddress(msg.Sender); err != nil {
		return errors.Wrap(err, "invalid sender address")
	}
	return msg.QuoteParams.Validate()
}

func (msg *MsgUpdateQuoteParams) GetSignBytes() []byte {
	return sdk.MustSortJSON(ModuleCdc.MustMarshalJSON(msg))
}

func (msg MsgUpdateQuoteParams) GetSigners() []sdk.AccAddress {
	addr, _ := sdk.AccAddressFromBech32(msg.Sender)
	return []sdk.AccAddress{addr}
}
