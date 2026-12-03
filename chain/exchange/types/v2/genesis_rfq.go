package v2

import (
	"errors"
	"fmt"
	"math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ethereum/go-ethereum/common"

	"github.com/InjectiveLabs/sdk-go/chain/exchange/types"
)

// MaxRFQQuoteActivationsPerBlock bounds reserved replacement work at one height.
const MaxRFQQuoteActivationsPerBlock uint32 = 1_000

// ValidateRFQGenesis checks the state needed to reconstruct the resting quote book.
func (gs GenesisState) ValidateRFQGenesis() error {
	sequences, err := gs.rfqGenesisArrivalSequences()
	if err != nil || gs.Rfq == nil {
		return err
	}
	rfq := gs.Rfq
	if rfq.Params != nil {
		if err := rfq.Params.Validate(); err != nil {
			return fmt.Errorf("invalid RFQ genesis parameters: %w", err)
		}
	}
	epochs, err := rfq.validateEpochs()
	if err != nil {
		return err
	}
	if err := rfq.validateCutoffs(sequences); err != nil {
		return err
	}
	return rfq.validateQuotes(sequences, epochs)
}

type rfqGenesisQuoteID struct {
	market, owner, hash common.Hash
}

type rfqGenesisSequence struct {
	market common.Hash
	value  uint64
}

func (rfq *RFQGenesisState) validateQuotes(sequences map[common.Hash]uint64, epochs rfqGenesisEpochs) error {
	booked := make(map[rfqGenesisQuoteID]*RFQGenesisQuote, len(rfq.Quotes))
	pending := make(map[rfqGenesisQuoteID]struct{}, len(rfq.PendingQuotes))
	arrivals := make(map[rfqGenesisSequence]struct{}, len(rfq.Quotes)+len(rfq.PendingQuotes))
	for _, entry := range rfq.Quotes {
		id, err := validateRFQGenesisQuote(entry, sequences, arrivals, epochs)
		if err != nil {
			return err
		}
		if _, exists := booked[id]; exists {
			return fmt.Errorf("duplicate booked RFQ genesis quote %s in market %s", id.hash, id.market)
		}
		booked[id] = entry
	}

	sources := make(map[rfqGenesisQuoteID]struct{}, len(rfq.PendingQuotes))
	reserved := make(map[uint64]uint32)
	for _, replacement := range rfq.PendingQuotes {
		entry := replacement.GetEntry()
		id, err := validateRFQGenesisQuote(entry, sequences, arrivals, epochs)
		if err != nil {
			return err
		}
		q := entry.Quote
		if len(q.Replaces) != common.HashLength || q.Order.OrderInfo.SubaccountId != id.owner.Hex() {
			return fmt.Errorf("invalid pending RFQ genesis quote identity %s", id.hash)
		}
		if booked[id] != nil {
			return fmt.Errorf("pending RFQ genesis quote %s is already booked", id.hash)
		}
		if _, exists := pending[id]; exists {
			return fmt.Errorf("duplicate pending RFQ genesis quote %s", id.hash)
		}
		pending[id] = struct{}{}
		source := rfqGenesisQuoteID{market: id.market, owner: id.owner, hash: common.Hash(q.Replaces)}
		if _, exists := sources[source]; exists {
			return fmt.Errorf("duplicate pending RFQ genesis replacement for %s", source.hash)
		}
		sources[source] = struct{}{}
		if original := booked[source]; original != nil {
			if original.ArrivalSequence >= entry.ArrivalSequence || uint64(original.Quote.Order.ExpirationBlock)+1 < q.ActiveFromHeight {
				return fmt.Errorf("invalid source window or sequence for pending RFQ genesis quote %s", id.hash)
			}
			if !original.Quote.Order.Fillable.Equal(q.Order.Fillable) {
				return fmt.Errorf("source and pending RFQ genesis quote %s must have matching fillable quantities", id.hash)
			}
		}
		if replacement.ActivationReserved {
			height := q.ActiveFromHeight
			if height == 0 || reserved[height] >= MaxRFQQuoteActivationsPerBlock {
				return fmt.Errorf("invalid or full RFQ genesis activation height %d", height)
			}
			reserved[height]++
		}
	}
	for _, replacement := range rfq.PendingQuotes {
		entry := replacement.Entry
		source := rfqGenesisQuoteID{
			market: common.HexToHash(entry.MarketId),
			owner:  entry.Quote.Order.SubaccountID(),
			hash:   common.Hash(entry.Quote.Replaces),
		}
		if _, exists := pending[source]; exists {
			return fmt.Errorf("pending RFQ genesis source %s is itself pending", source.hash)
		}
	}
	return nil
}

func validateRFQGenesisQuote(
	entry *RFQGenesisQuote, sequences map[common.Hash]uint64, arrivals map[rfqGenesisSequence]struct{}, epochs rfqGenesisEpochs,
) (rfqGenesisQuoteID, error) {
	var id rfqGenesisQuoteID
	if entry == nil || entry.Quote == nil || !types.IsHexHash(entry.MarketId) {
		return id, errors.New("invalid RFQ genesis quote market or body")
	}
	q := entry.Quote
	order := &q.Order
	if len(order.OrderHash) != common.HashLength || !types.IsHexHash(order.OrderInfo.SubaccountId) {
		return id, errors.New("invalid RFQ genesis quote hash or owner")
	}
	id = rfqGenesisQuoteID{market: common.HexToHash(entry.MarketId), owner: order.SubaccountID(), hash: common.Hash(order.OrderHash)}
	if types.IsDefaultSubaccountID(id.owner) {
		return id, fmt.Errorf("invalid default subaccount for RFQ genesis quote %s", id.hash)
	}
	if q.QuoteEpoch > epochs.subaccounts[id.owner]+epochs.makers[string(types.SubaccountIDToSdkAddress(id.owner))] {
		return id, fmt.Errorf("future RFQ genesis quote epoch %d for quote %s", q.QuoteEpoch, id.hash)
	}
	sequence := entry.ArrivalSequence
	if sequence == 0 || sequence > sequences[id.market] {
		return id, fmt.Errorf("invalid RFQ genesis quote sequence %d in market %s", sequence, id.market)
	}
	arrival := rfqGenesisSequence{market: id.market, value: sequence}
	if _, exists := arrivals[arrival]; exists {
		return id, fmt.Errorf("duplicate RFQ genesis quote sequence %d in market %s", sequence, id.market)
	}
	arrivals[arrival] = struct{}{}

	quote := QuoteOrder{
		Order:            *order.ToDerivativeOrder(entry.MarketId),
		MaxMarkDeviation: q.MaxMarkDeviation,
		MaxFeeRate:       q.MaxFeeRate,
	}
	if err := quote.ValidateSidePriceAndQuantity(); err != nil {
		return id, fmt.Errorf("invalid RFQ genesis terms for quote %s: %w", id.hash, err)
	}
	if err := ValidateRFQMakerQuoteMargin(order.Margin); err != nil {
		return id, fmt.Errorf("invalid RFQ genesis margin for quote %s: %w", id.hash, err)
	}
	if err := quote.ValidateMetadata(); err != nil {
		return id, fmt.Errorf("invalid RFQ genesis metadata for quote %s: %w", id.hash, err)
	}
	if !types.SafeIsPositiveDec(order.Fillable) || order.Fillable.GT(order.OrderInfo.Quantity) {
		return id, fmt.Errorf("invalid RFQ genesis fillable quantity for quote %s", id.hash)
	}
	if order.ExpirationBlock <= 0 || q.ActiveFromHeight > uint64(order.ExpirationBlock) {
		return id, fmt.Errorf("invalid RFQ genesis height window for quote %s", id.hash)
	}
	if len(q.Replaces) != 0 && (len(q.Replaces) != common.HashLength || common.Hash(q.Replaces) == id.hash) {
		return id, fmt.Errorf("invalid RFQ genesis replaced hash for quote %s", id.hash)
	}
	return id, nil
}

type rfqGenesisEpochs struct {
	makers      map[string]uint64
	subaccounts map[common.Hash]uint64
}

func (rfq *RFQGenesisState) validateEpochs() (rfqGenesisEpochs, error) {
	epochs := rfqGenesisEpochs{
		makers:      make(map[string]uint64, len(rfq.MakerEpochs)),
		subaccounts: make(map[common.Hash]uint64, len(rfq.SubaccountEpochs)),
	}
	for _, entry := range rfq.MakerEpochs {
		maker, err := sdk.AccAddressFromBech32(entry.GetMaker())
		if err != nil || len(maker) != common.AddressLength || entry.GetEpoch() == 0 {
			return epochs, fmt.Errorf("invalid RFQ genesis maker epoch for %q", entry.GetMaker())
		}
		key := string(maker)
		if _, exists := epochs.makers[key]; exists {
			return epochs, fmt.Errorf("duplicate RFQ genesis maker epoch for %s", maker)
		}
		epochs.makers[key] = entry.Epoch
	}
	for _, entry := range rfq.SubaccountEpochs {
		if !types.IsHexHash(entry.GetSubaccountId()) || entry.GetEpoch() == 0 {
			return epochs, fmt.Errorf("invalid RFQ genesis subaccount epoch for %q", entry.GetSubaccountId())
		}
		owner := common.HexToHash(entry.SubaccountId)
		if _, exists := epochs.subaccounts[owner]; exists {
			return epochs, fmt.Errorf("duplicate RFQ genesis subaccount epoch for %s", owner)
		}
		if entry.Epoch > math.MaxUint64-epochs.makers[string(types.SubaccountIDToSdkAddress(owner))] {
			return epochs, fmt.Errorf("RFQ genesis combined epoch overflow for %s", owner)
		}
		epochs.subaccounts[owner] = entry.Epoch
	}
	return epochs, nil
}

func (rfq *RFQGenesisState) validateCutoffs(sequences map[common.Hash]uint64) error {
	seen := make(map[string]struct{}, len(rfq.Cutoffs))
	for _, entry := range rfq.Cutoffs {
		if !types.IsHexHash(entry.GetMarketId()) {
			return fmt.Errorf("invalid RFQ genesis cutoff market %q", entry.GetMarketId())
		}
		market := common.HexToHash(entry.MarketId)
		sequence := entry.ArrivalSequence
		if sequence == 0 || sequence > sequences[market] {
			return fmt.Errorf("invalid RFQ genesis cutoff sequence %d in market %s", sequence, market)
		}
		key := string(market[:])
		if entry.SubaccountId != "" {
			if !types.IsHexHash(entry.SubaccountId) {
				return fmt.Errorf("invalid RFQ genesis cutoff subaccount %q", entry.SubaccountId)
			}
			owner := common.HexToHash(entry.SubaccountId)
			key += string(owner[:])
		}
		if _, exists := seen[key]; exists {
			return fmt.Errorf("duplicate RFQ genesis cutoff for market %s subaccount %s", market, entry.SubaccountId)
		}
		seen[key] = struct{}{}
		if !validRFQGenesisPruneCursor(entry, sequences[market]) {
			return fmt.Errorf("invalid RFQ genesis prune cursor for market %s subaccount %s", market, entry.SubaccountId)
		}
	}
	return nil
}

func validRFQGenesisPruneCursor(entry *RFQGenesisCutoff, lastSequence uint64) bool {
	cursor := entry.PruneCursor
	if len(cursor) == 0 {
		return true
	}
	if !entry.PrunePending || cursor[len(cursor)-1] != 0 {
		return false
	}
	if entry.SubaccountId != "" {
		return len(cursor) == common.HashLength+1
	}
	const bookCursorLen = 1 + 40 + types.Uint64BytesLen + common.HashLength + 1
	if len(cursor) != bookCursorLen || (cursor[0] != types.FalseByte && cursor[0] != types.TrueByte) {
		return false
	}
	sequence, err := types.ReadQuoteBookSequence(cursor[1 : len(cursor)-1])
	return err == nil && sequence <= lastSequence
}
