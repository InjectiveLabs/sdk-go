package types

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/big"
	"slices"
	"strings"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ethereum/go-ethereum/common"
	"github.com/shopspring/decimal"
)

const (
	// module name
	ModuleName = "exchange"

	// StoreKey to be used when creating the KVStore
	StoreKey = ModuleName
	// ObjectStoreKey is the key to access the exchange object store, reset on Commit.
	ObjectStoreKey = "object:" + ModuleName
	TStoreKey      = "transient_exchange"
)
const PriceDecimalPlaces = 18
const DefaultQueryOrderbookLimit uint64 = 20
const Uint64BytesLen = 8

var (
	// Keys for store prefixes
	DepositsPrefix                       = []byte{0x01} // prefix for each key to a Deposit
	SubaccountTradeNoncePrefix           = []byte{0x02} // prefix for each key to a Subaccount Trade Nonce
	SubaccountOrderbookMetadataPrefix    = []byte{0x03} // prefix for each key to a Subaccount Orderbook Metadata
	SubaccountOrderPrefix                = []byte{0x04} // prefix for each key to a Subaccount derivative limit Order
	SubaccountMarketOrderIndicatorPrefix = []byte{0x05} // prefix for each key to a Subaccount market order indicator
	SubaccountLimitOrderIndicatorPrefix  = []byte{0x06} // prefix for each key to a Subaccount limit order indicator
	SpotExchangeEnabledKey               = []byte{0x07} // key for whether spot exchange is enabled
	DerivativeExchangeEnabledKey         = []byte{0x08} // key for whether derivative exchange is enabled
	MarketHistoricalTradeRecordsPrefix   = []byte{0x09} // prefix for each key to a market's historical trade records
	OrderbookSequencePrefix              = []byte{0x0a} // prefix for each key to a market's orderbook sequence
	SubaccountMarketVolumePrefix         = []byte{0x0b} // prefix for each key to the aggregate volume for a subaccount in a market
	MarketVolumePrefix                   = []byte{0x0c} // prefix for each key to the aggregate volume for a market
	ParamsKey                            = []byte{0x0d} // prefix for module params
	SubaccountCidPrefix                  = []byte{0x0e} // prefix for each
	DenomMinNotionalPrefix               = []byte{0x0f} // prefix for each denom min notional

	DenomDecimalsPrefix              = []byte{0x10} // prefix for denom decimals
	SpotMarketsPrefix                = []byte{0x11} // prefix for each key to a spot market by (isEnabled, marketID)
	SpotLimitOrdersPrefix            = []byte{0x12} // prefix for each key to a spot order, by (marketID, direction, price level, order hash)
	SpotMarketOrdersPrefix           = []byte{0x13} // prefix for each key to a spot order, by (marketID, direction, price level, order hash)
	SpotLimitOrdersIndexPrefix       = []byte{0x14} // prefix for each key to a spot order index, by (marketID, direction, subaccountID, order hash)
	SpotMarketOrderIndicatorPrefix   = []byte{0x15} // prefix for each key to a spot market order indicator, by marketID and direction
	SpotMarketParamUpdateScheduleKey = []byte{0x16} // prefix for a key to save scheduled spot market params update
	SpotMarketForceCloseInfoKey      = []byte{0x17} // prefix for a key to save scheduled spot market closures
	SpotOrderbookLevelsPrefix        = []byte{0x18} // prefix for each key to the spot orderbook for a given marketID and direction

	DerivativeMarketPrefix                     = []byte{0x21} // prefix for each key to a derivative market by (isEnabled, marketID)
	DerivativeLimitOrdersPrefix                = []byte{0x22} // prefix for each key to a derivative limit order, by (marketID, direction, price level, order hash)
	DerivativeMarketOrdersPrefix               = []byte{0x23} // prefix for each key to a derivative order, by (marketID, direction, price level, order hash)
	DerivativeLimitOrdersIndexPrefix           = []byte{0x24} // prefix for each key to a derivative order index, by (marketID, direction, subaccountID, order hash)
	DerivativeLimitOrderIndicatorPrefix        = []byte{0x25} // prefix for each key to a derivative limit order indicator, by marketID and direction
	DerivativeMarketOrderIndicatorPrefix       = []byte{0x26} // prefix for each key to a derivative market order indicator, by marketID and direction
	DerivativePositionsPrefix                  = []byte{0x27} // prefix for each key to a Position
	DerivativeMarketParamUpdateScheduleKey     = []byte{0x28} // prefix for a key to save scheduled derivative market params update
	DerivativeMarketScheduledSettlementInfo    = []byte{0x29} // prefix for a key to save scheduled derivative market settlements
	DerivativePositionModifiedSubaccountPrefix = []byte{0x2a} // prefix for a key to save a list of subaccountIDs by marketID
	DerivativeOrderbookLevelsPrefix            = []byte{0x2b} // prefix for each key to the derivative orderbook for a given marketID and direction

	// prefix for each key to a subaccount derivative market order (transient), by (marketID, subaccountID, direction, price, order hash)
	SubaccountDerivativeMarketOrderPrefix = []byte{0x2c}

	PerpetualMarketFundingPrefix             = []byte{0x31} // prefix for each key to a perpetual market's funding state
	PerpetualMarketInfoPrefix                = []byte{0x32} // prefix for each key to a perpetual market's market info
	ExpiryFuturesMarketInfoPrefix            = []byte{0x33} // prefix for each key to a expiry futures market's market info
	ExpiryFuturesMarketInfoByTimestampPrefix = []byte{0x34} // prefix for each index key to a expiry futures market's market info
	DerivativeMarketOpenInterestPrefix       = []byte{0x35} // prefix for each key to a derivative market's open interest
	FundingV2MarketIndexPrefix               = []byte{0x36} // perpetual markets using funding v2, excluding terminal quarantine
	PerpetualFundingByTimestampPrefix        = []byte{0x37} // active perpetual markets by next funding timestamp and market ID

	IsFirstFeeCycleFinishedKey = []byte{0x3c} // key to the fee discount is first cycle finished

	TradingRewardCampaignInfoKey                  = []byte{0x40} // key to the TradingRewardCampaignInfo
	TradingRewardMarketQualificationPrefix        = []byte{0x41} // prefix for each key to a market's qualification/disqualification status
	TradingRewardMarketPointsMultiplierPrefix     = []byte{0x42} // prefix for each key to a market's Volume Multiplier
	TradingRewardCampaignRewardPoolPrefix         = []byte{0x43} // prefix for each key to a campaign's reward pool
	TradingRewardCurrentCampaignEndTimeKey        = []byte{0x44} // key to the current campaign's end time
	TradingRewardCampaignTotalPointsKey           = []byte{0x45} // key to the total trading reward points for the current campaign
	TradingRewardAccountPointsPrefix              = []byte{0x46} // prefix for each key to an account's current campaign reward points
	TradingRewardCampaignRewardPendingPoolPrefix  = []byte{0x47} // prefix for each key to a campaign's reward pending pool
	TradingRewardAccountPendingPointsPrefix       = []byte{0x48} // prefix for each key to an account's current campaign reward points
	TradingRewardCampaignTotalPendingPointsPrefix = []byte{0x49} // prefix to the total trading reward points for the current campaign

	FeeDiscountMarketQualificationPrefix = []byte{0x50} // prefix for each key to a market's qualification/disqualification status
	FeeDiscountBucketCountKey            = []byte{0x51} // key to the fee discount bucket count
	FeeDiscountBucketDurationKey         = []byte{0x52} // key to the fee discount bucket duration
	FeeDiscountCurrentBucketStartTimeKey = []byte{0x53} // key to the current bucket start timestamp
	FeeDiscountScheduleKey               = []byte{0x54} // key to the fee discount schedule

	FeeDiscountAccountTierPrefix                  = []byte{0x56} // prefix to each account's fee discount tier and TTL timestamp
	FeeDiscountBucketAccountVolumePrefix          = []byte{0x57} // prefix to each account's volume for a given bucket
	FeeDiscountAccountPastBucketTotalVolumePrefix = []byte{0x58} // prefix to each account's total past bucket volume amount FeeDiscountAccountIndicatorPrefix
	FeeDiscountAccountOrderIndicatorPrefix        = []byte{0x59} // prefix to each account's transient indicator if the account has placed an order that block that is relevant for fee discounts

	IsOptedOutOfRewardsPrefix = []byte{0x60} // prefix to each account's address key

	BinaryOptionsMarketPrefix                    = []byte{0x61} // prefix for each key to a binary options market by (isEnabled, marketID)
	BinaryOptionsMarketExpiryTimestampPrefix     = []byte{0x62} // prefix for each key to a binary options marketID by expiration timestamp
	BinaryOptionsMarketSettlementTimestampPrefix = []byte{0x63} // prefix for each key to a binary options marketID by settlement timestamp
	BinaryOptionsMarketSettlementSchedulePrefix  = []byte{0x64} // prefix for a key to save scheduled binary options marketID for settlement
	BinaryOptionsMarketParamUpdateSchedulePrefix = []byte{0x65} // prefix for a key to save scheduled binary options market params update

	// old legacy prefixes
	// SpotConditionalMarketOrdersPrefix            = []byte{0x70} // prefix for a key to save conditional spot market orders: marketID + direction + triggerPrice + orderHash ⇒ spotMarketOrder
	// SpotConditionalMarketOrdersIndexPrefix       = []byte{0x71} // prefix for a key to save conditional spot market orders index: marketID + direction + subaccountID + orderHash ⇒ triggerPrice
	// SpotConditionalLimitOrdersPrefix             = []byte{0x72} // prefix for a key to save conditional spot limit orders: marketID + direction + triggerPrice + orderHash ⇒ spotLimitOrder
	// SpotConditionalLimitOrdersIndexPrefix        = []byte{0x73} // prefix for a key to save conditional spot limit orders index: marketID + direction + subaccountID + orderHash ⇒ triggerPrice
	DerivativeConditionalMarketOrdersPrefix      = []byte{0x74} // prefix for a key to save conditional derivative market orders: marketID + direction + triggerPrice + orderHash ⇒ derivativeMarketOrder
	DerivativeConditionalMarketOrdersIndexPrefix = []byte{0x75} // prefix for a key to save conditional derivative market orders index: marketID + direction + subaccountID + orderHash ⇒ triggerPrice
	DerivativeConditionalLimitOrdersPrefix       = []byte{0x76} // prefix for a key to save conditional derivative limit orders: marketID + direction + triggerPrice + orderHash ⇒ derivativeLimitOrder
	DerivativeConditionalLimitOrdersIndexPrefix  = []byte{0x77} // prefix for a key to save conditional derivative limit orders index: marketID + direction + subaccountID + orderHash ⇒ triggerPrice
	ConditionalOrderInvalidationFlagPrefix       = []byte{0x78} // prefix for a key to save flags to invalidate conditional orders

	AtomicMarketOrderTakerFeeMultiplierKey = []byte{0x79} // key to store individual market atomic take fee multiplier

	GrantAuthorizationsPrefix            = []byte{0x80} // prefix to store individual stake grants by (granter, grantee)
	TotalGrantAmountPrefix               = []byte{0x81} // prefix to store the total granted amount by granter
	LastGranterDelegationCheckTimePrefix = []byte{0x82} // prefix to store the last timestamp that the granter's delegations were checked
	ActiveGrantPrefix                    = []byte{0x83} // prefix to store the grantee's active grant

	// Derived fee-tier cache generations. Genesis import discards fee tiers, so these are not exported.
	FeeDiscountGrantGenerationPrefix        = []byte{0xc1} // granter -> uint64 generation
	FeeDiscountAccountGrantGenerationPrefix = []byte{0xc2} // account -> granter address || uint64 generation

	MarketBalanceKey             = []byte{0x84} // key for each key to a MarketBalance
	OrderExpirationsPrefix       = []byte{0x85} // prefix to store order expirations
	OrderExpirationMarketsPrefix = []byte{0x86} // prefix to store markets with order expirations
	PostOnlyModeCancellationKey  = []byte{0x87} // key to mark post-only mode cancellation for next BeginBlock

	TransientAtomicPerpetualVwapPrefix           = []byte{0x88} // prefix for transient atomic perpetual market VWAP data
	ObjectCachedParamsKey                        = []byte{0x89} // key for cached params in object store (block-scoped)
	ObjectCachedWhiteKnightLiquidatorsKey        = []byte{0x8a} // key for cached white knight liquidators set in object store (block-scoped)
	ObjectCachedSwapAllowedMarketsKey            = []byte{0x9c} // key for cached swap allowed-markets set in object store (block-scoped)
	TransientSyntheticPerpetualFundingVwapPrefix = []byte{0x8b} // prefix for transient synthetic perpetual funding VWAP data

	// SubaccountRiskProfilePrefix | subaccountID(32B) -> v2.SubaccountRiskProfile (proto bytes)
	SubaccountRiskProfilePrefix = []byte{0x8c}
	// ActiveDerivativeMarketsBySubaccountPrefix || subaccount_id || market_id -> []byte{}
	ActiveDerivativeMarketsBySubaccountPrefix = []byte{0x8d}
	// ActiveDerivativeOrderMarketsBySubaccountPrefix || subaccount_id || market_id -> []byte{}
	ActiveDerivativeOrderMarketsBySubaccountPrefix = []byte{0x8e}

	ObjectCrossPoolSnapshotCacheKey = []byte{0x8f} // key for cross-pool snapshot cache in object store (block-scoped)
	// ObjectCrossPoolAdmissionOLRDirtyKey prefixes the per-owner admission-OLR marker in the object
	// store (block-scoped): ObjectCrossPoolAdmissionOLRDirtyKey || owner.
	ObjectCrossPoolAdmissionOLRDirtyKey = []byte{0x92}

	// CrossMarginLastLiquidationBlockPrefix | subaccountID(32B) | quoteDenom -> uint64 (block height)
	CrossMarginLastLiquidationBlockPrefix = []byte{0x90}
	// TransientCrossMarginRestingVanillaAdmissionPrefix | marketID(32B) | side -> uint64.
	// Counts transitions that can add durable cross-margin vanilla makers during the
	// current block. It lives only in the transient store and bounds how quickly a
	// terminally rejected resting prefix can be replenished.
	TransientCrossMarginRestingVanillaAdmissionPrefix = []byte{0x91}
	// SpotLimitOrderDenomIndexPrefix | subaccountID | len(lockingDenom) | lockingDenom | marketID | side -> count
	SpotLimitOrderDenomIndexPrefix = []byte{0x95}
	// TransientSpotLimitOrderDenomIndexPrefix | subaccountID | len(lockingDenom) | lockingDenom | marketID | side -> count
	TransientSpotLimitOrderDenomIndexPrefix = []byte{0x96}
	// TransientSpotMarketOrderDenomIndexPrefix | subaccountID | len(lockingDenom) | lockingDenom | marketID | side | orderHash -> []byte{}
	TransientSpotMarketOrderDenomIndexPrefix = []byte{0x97}

	// SpotOrderAggregateCountByDenomPrefix | subaccountID | len(lockingDenom) | lockingDenom -> count.
	// Aggregate counter for resting spot limit orders, summed across markets+sides.
	// Read alongside the transient counter at admission time to enforce the
	// MaxCrossMarginSpotOrdersPerSubaccountPerDenom cap.
	SpotOrderAggregateCountByDenomPrefix = []byte{0x98}
	// TransientSpotOrderAggregateCountByDenomPrefix | subaccountID | len(lockingDenom) | lockingDenom -> count.
	// Aggregate counter for transient spot orders (limit + market), summed
	// across markets+sides. Lives in the transient store; reset between blocks.
	TransientSpotOrderAggregateCountByDenomPrefix = []byte{0x99}
	// SubaccountTransientMarketOrderIndicatorByAccountPrefix | subaccountID | marketID -> {}.
	// Per-subaccount mirror of `SubaccountMarketOrderIndicatorPrefix`. Lives in
	// the transient store; written alongside every global indicator write so
	// per-subaccount discovery readers (cross-margin snapshot rebuild,
	// cancel-first liquidation sweep) can iterate target-bounded keys instead of
	// the global block-wide indicator store. The transient store flushes between
	// blocks so no explicit delete path is needed.
	SubaccountTransientMarketOrderIndicatorByAccountPrefix = []byte{0x9a}
	// SubaccountTransientLimitOrderIndicatorByAccountPrefix | subaccountID | marketID -> {}.
	// Per-subaccount mirror of `SubaccountLimitOrderIndicatorPrefix`; same
	// rationale and lifecycle as the market-order variant above.
	SubaccountTransientLimitOrderIndicatorByAccountPrefix = []byte{0x9b}
	// DerivativeReducingLimitOrdersPrefix mirrors resting derivative orders that
	// are currently the best-priced close candidate for their subaccount, keyed by the same
	// market|side|price|hash suffix as the main book. It lets reference-outage
	// matching find close liquidity without traversing or cancelling every gated
	// opening maker.
	DerivativeReducingLimitOrdersPrefix = []byte{0xa2}
	// DerivativeLimitOrdersBySubaccountPricePrefix is a derived, price-ordered
	// index of persistent derivative orders. It lets position-side transitions
	// select one best close candidate in O(1), rather than scanning up to the
	// account's full resting-order allowance during EndBlock persistence.
	DerivativeLimitOrdersBySubaccountPricePrefix = []byte{0xa3}
	// NOTE: persistent/transient prefixes 0x9c–0x9e were the IC-1087 liquidation
	// hard-blocked maker cursor keys (cursor, scheduled-settlement recovery version,
	// cursor dependencies). That design was removed on the base branch along with
	// the cursor itself, so those store prefixes are unused here. The object store
	// has a separate keyspace and already uses 0x9c for ObjectCachedSwapAllowedMarketsKey.
	// The per-market margin-mode keys below deliberately
	// keep their allocated 0x9f–0xa1 values rather than sliding down into the gap:
	// they are already referenced by ic-990 state and renumbering buys nothing.
	// SubaccountMarketRiskModePrefix | subaccountID(32B) | marketID(32B) -> v2.RiskMode (single byte).
	// Explicit per-(subaccount, market) margin-mode override. Absence means the
	// market follows the subaccount's risk-profile mode.
	SubaccountMarketRiskModePrefix = []byte{0x9f}
	// SubaccountMarketRiskModeCountPrefix | subaccountID(32B) -> uint64
	// (big-endian) count of the subaccount's per-market margin-mode override
	// records. Deleted at zero, so key absence lets effective-mode resolution
	// skip the per-market record read for subaccounts without overrides.
	SubaccountMarketRiskModeCountPrefix = []byte{0xa0}
	// SubaccountCrossOverrideCountPrefix | subaccountID(32B) -> uint64
	// (big-endian) count of the subaccount's CROSS-valued per-market override
	// records. Deleted at zero. Powers the O(1) pool-existence predicate:
	// a subaccount can have cross-margin exposure iff its risk profile is
	// cross or this count is positive — no activity scans on any gate path.
	SubaccountCrossOverrideCountPrefix = []byte{0xa1}

	// SettledMarketPendingInsurancePrefix marks markets that have reached a terminal
	// status (Demolished or Expired) and whose pending insurance redemptions have not
	// been settled yet. Written by the market setters so that no status-mutating
	// caller can be missed, and drained by the insurance EndBlocker in the same block.
	SettledMarketPendingInsurancePrefix = []byte{0xaf}
	// OrderExpirationCountPrefix | expiry height -> uint64, in persistent and transient stores.
	OrderExpirationCountPrefix = []byte{0xb0}
	// TransientOrderExpirationReservationPrefix | order hash -> expiry height.
	TransientOrderExpirationReservationPrefix = []byte{0xb1}
	// AddressOrderCountPrefix | address(20B) -> uint64, in persistent and transient stores.
	AddressOrderCountPrefix = []byte{0xb2}
	// AddressOrderSubaccountCountPrefix | subaccountID(32B) | marketID(32B) -> live order count.
	AddressOrderSubaccountCountPrefix = []byte{0xb3}
	// OutflowGuardBucketPrefix | hour index (uint64 BE) | denom -> signed net outflow in base units (Int bytes).
	OutflowGuardBucketPrefix = []byte{0xb4}
	// OutflowGuardLastPricePrefix | denom -> hour index (uint64 BE) | last good price (LegacyDec bytes).
	OutflowGuardLastPricePrefix = []byte{0xb5}
	// OutflowGuardExemptBucketPrefix | hour index (uint64 BE) | denom -> signed net outflow of the exempt addresses in base units (Int bytes).
	OutflowGuardExemptBucketPrefix = []byte{0xb6}

	FeeVolumeCurrentPrefix         = []byte{0xb7} // generation | account -> timestamp | unsigned decimal
	FeeVolumeHistoryPrefix         = []byte{0xb8} // generation | account -> completed buckets and running total
	FeeVolumeFallbackPrefix        = []byte{0xb9} // generation | timestamp | account -> unsigned decimal
	FeeVolumeExpiryPrefix          = []byte{0xba} // generation | last-write bucket | account -> empty
	FeeVolumeFirstBucketKey        = []byte{0xbb} // first populated bucket in this generation (grace period)
	FeeTierGenerationKey           = []byte{0xbc} // schedule revision; invalidates cached tiers without scanning
	FeeTierAccountGenerationPrefix = []byte{0xbd} // account -> schedule revision
	FeeTierCleanupCursorKey        = []byte{0xbe} // last tier-cache key visited by bounded cleanup
	FeeVolumeMigrationCursorKey    = []byte{0xbf} // block height | generation | bucket | last account (empty wraps)
	FeeVolumeGenerationKey         = []byte{0xc0} // uint64; zero reads the pre-upgrade bucket namespace

	DerivativeOrderMarginRefundsMigratedKey = []byte{0xc3} // completed legacy isolated-order hold rebase

	// OutflowGuardBlockedKey -> []byte{1} while the outflow guard's manual block
	// (MsgSetOutflowGuardBlocked) is set; absent otherwise.
	OutflowGuardBlockedKey = []byte{0xc4}

	QuoteBookPrefix                       = []byte{0xc3} // market | side | price | sequence | quote hash
	QuotesBySubaccountPrefix              = []byte{0xc4} // subaccount | market | quote hash
	QuoteArrivalSequencePrefix            = []byte{0xc5} // market -> last allocated arrival sequence (uint64 BE)
	QuoteSubaccountMarketCountPrefix      = []byte{0xc6} // subaccount | market -> occupied quote slots across both sides (uint64 BE)
	QuoteExpiryPrefix                     = []byte{0xc7} // expiration height (uint64 BE) | market | quote hash | subaccount -> empty
	QuoteReplacementsBySourcePrefix       = []byte{0xc8} // subaccount | market | source hash -> sequence (uint64 BE) | pending RestingQuote
	QuoteReplacementSourcesPrefix         = []byte{0xc9} // subaccount | market | pending hash -> source hash
	QuoteReplacementActivationPrefix      = []byte{0xca} // activation height (uint64 BE) | subaccount | market | source hash -> empty
	QuoteReplacementActivationCountPrefix = []byte{0xcb} // activation height (uint64 BE) -> scheduled replacements (uint32 BE)
	QuoteParamsKey                        = []byte{0xcc} // persisted native RFQ parameters
	QuoteEpochPrefix                      = []byte{0xcd} // subaccount -> current quote epoch (uint64 BE)
	QuoteMakerEpochPrefix                 = []byte{0xce} // maker address -> allowlist removal epoch (uint64 BE)
	QuoteInvalidationSequencePrefix       = []byte{0xcf} // market [| subaccount] -> invalid through arrival sequence (uint64 BE)
	QuoteInvalidationPrunePrefix          = []byte{0xd0} // market [| subaccount] -> next cleanup cursor
	QuoteMakerCountPrefix                 = []byte{0xd2} // maker address -> occupied RFQ slots across all markets (uint64 BE)
	TransientQuoteMakerUpdatePrefix       = []byte{0xd1} // maker address -> successful update this block
	QuoteEpochPrunePrefix                 = []byte{0xd3} // subaccount (32 bytes) or maker address (20 bytes) -> next cleanup cursor

	// ObjectOutflowGuardStateKey holds the outflow guard's per-block prices and headroom in the
	// object store (block-scoped).
	ObjectOutflowGuardStateKey = []byte{0x9d}
)

// GetOutflowGuardBucketKey returns the store key of a denom's hourly outflow bucket.
func GetOutflowGuardBucketKey(hour uint64, denom string) []byte {
	return slices.Concat(OutflowGuardBucketPrefix, sdk.Uint64ToBigEndian(hour), []byte(denom))
}

// GetOutflowGuardExemptBucketKey returns the store key of a denom's hourly exempt flow bucket.
func GetOutflowGuardExemptBucketKey(hour uint64, denom string) []byte {
	return slices.Concat(OutflowGuardExemptBucketPrefix, sdk.Uint64ToBigEndian(hour), []byte(denom))
}

// GetOutflowGuardLastPriceKey returns the store key of a tracked denom's last good price.
func GetOutflowGuardLastPriceKey(denom string) []byte {
	return slices.Concat(OutflowGuardLastPricePrefix, []byte(denom))
}

func GetSubaccountCidKey(subaccountID common.Hash, cid string) []byte {
	return append(SubaccountCidPrefix, append(subaccountID.Bytes(), cid...)...)
}

func ParseMarketDirectionAndOrderHashFromSubaccountCidValue(key []byte) (marketID common.Hash, direction byte, orderHash common.Hash) {
	marketID = common.BytesToHash(key[:common.HashLength])
	direction = key[common.HashLength]
	orderHash = common.BytesToHash(key[common.HashLength+1:])
	return marketID, direction, orderHash
}

// GetFeeDiscountAccountVolumeInBucketKey provides the key for the account's volume in the given bucket
func GetFeeDiscountAccountVolumeInBucketKey(bucketStartTimestamp int64, account sdk.AccAddress) []byte {
	timeBz := sdk.Uint64ToBigEndian(uint64(bucketStartTimestamp))
	accountBz := account.Bytes()

	buf := make([]byte, 0, len(FeeDiscountBucketAccountVolumePrefix)+len(timeBz)+len(accountBz))
	buf = append(buf, FeeDiscountBucketAccountVolumePrefix...)
	buf = append(buf, timeBz...)
	buf = append(buf, accountBz...)
	return buf
}

func ParseFeeDiscountBucketAccountVolumeIteratorKey(key []byte) (bucketStartTimestamp int64, account sdk.AccAddress) {
	timeBz := key[:Uint64BytesLen]
	accountBz := key[Uint64BytesLen:]
	return int64(sdk.BigEndianToUint64(timeBz)), sdk.AccAddress(accountBz)
}

func ParseTradingRewardAccountPendingPointsKey(key []byte) (bucketStartTimestamp int64, account sdk.AccAddress) {
	timeBz := key[:Uint64BytesLen]
	accountBz := key[Uint64BytesLen:]
	return int64(sdk.BigEndianToUint64(timeBz)), sdk.AccAddress(accountBz)
}

// GetFeeDiscountPastBucketAccountVolumeKey provides the key for the account's total past bucket volume.
func GetFeeDiscountPastBucketAccountVolumeKey(account sdk.AccAddress) []byte {
	accountBz := account.Bytes()
	return append(FeeDiscountAccountPastBucketTotalVolumePrefix, accountBz...)
}

// GetFeeDiscountAccountOrderIndicatorKey provides the key for the transient indicator if the account has placed an order that block
func GetFeeDiscountAccountOrderIndicatorKey(account sdk.AccAddress) []byte {
	accountBz := account.Bytes()
	return append(FeeDiscountAccountOrderIndicatorPrefix, accountBz...)
}

// GetFeeDiscountAccountTierKey provides the key for the account's fee discount tier.
func GetFeeDiscountAccountTierKey(account sdk.AccAddress) []byte {
	accountBz := account.Bytes()

	buf := make([]byte, 0, len(FeeDiscountAccountTierPrefix)+len(accountBz))
	buf = append(buf, FeeDiscountAccountTierPrefix...)
	buf = append(buf, accountBz...)
	return buf
}

// GetIsOptedOutOfRewardsKey provides the key for the opted out rewards address
func GetIsOptedOutOfRewardsKey(account sdk.AccAddress) []byte {
	accountBz := account.Bytes()

	buf := make([]byte, 0, len(IsOptedOutOfRewardsPrefix)+len(accountBz))
	buf = append(buf, IsOptedOutOfRewardsPrefix...)
	buf = append(buf, accountBz...)
	return buf
}

// GetFeeDiscountMarketQualificationKey provides the key for the market fee discount qualification status
func GetFeeDiscountMarketQualificationKey(marketID common.Hash) []byte {
	return append(FeeDiscountMarketQualificationPrefix, marketID.Bytes()...)
}

// GetCampaignRewardPoolKey provides the key for a reward pool for a given start time
func GetCampaignRewardPoolKey(startTimestamp int64) []byte {
	return append(TradingRewardCampaignRewardPoolPrefix, sdk.Uint64ToBigEndian(uint64(startTimestamp))...)
}

// GetCampaignRewardPendingPoolKey provides the key for a pending reward pool for a given start time
func GetCampaignRewardPendingPoolKey(startTimestamp int64) []byte {
	return append(TradingRewardCampaignRewardPendingPoolPrefix, sdk.Uint64ToBigEndian(uint64(startTimestamp))...)
}

// GetCampaignMarketQualificationKey provides the key for the market trading rewards qualification status
func GetCampaignMarketQualificationKey(marketID common.Hash) []byte {
	return append(TradingRewardMarketQualificationPrefix, marketID.Bytes()...)
}

// GetTradingRewardsMarketPointsMultiplierKey provides the key for the market trading rewards multiplier
func GetTradingRewardsMarketPointsMultiplierKey(marketID common.Hash) []byte {
	return append(TradingRewardMarketPointsMultiplierPrefix, marketID.Bytes()...)
}

// GetTradingRewardAccountPointsKey provides the key for the account's trading rewards points.
func GetTradingRewardAccountPointsKey(account sdk.AccAddress) []byte {
	return append(TradingRewardAccountPointsPrefix, account.Bytes()...)
}

// GetTradingRewardAccountPendingPointsPrefix provides the prefix for the account's trading rewards pending points.
func GetTradingRewardAccountPendingPointsPrefix(pendingPoolStartTimestamp int64) []byte {
	return append(TradingRewardAccountPendingPointsPrefix, sdk.Uint64ToBigEndian(uint64(pendingPoolStartTimestamp))...)
}

// GetTradingRewardAccountPendingPointsKey provides the key for the account's trading rewards pending points.
func GetTradingRewardAccountPendingPointsKey(account sdk.AccAddress, pendingPoolStartTimestamp int64) []byte {
	return append(append(TradingRewardAccountPendingPointsPrefix, sdk.Uint64ToBigEndian(uint64(pendingPoolStartTimestamp))...), account.Bytes()...)
}

// GetTradingRewardTotalPendingPointsKey provides the key for the total pending trading rewards points.
func GetTradingRewardTotalPendingPointsKey(pendingPoolStartTimestamp int64) []byte {
	return append(TradingRewardCampaignTotalPendingPointsPrefix, sdk.Uint64ToBigEndian(uint64(pendingPoolStartTimestamp))...)
}

// GetTradingRewardAccountPendingPointsStartTimestamp provides the start timestamp of the pending points pool.
func GetTradingRewardAccountPendingPointsStartTimestamp(pendingPoolStartTimestamp []byte) int64 {
	return int64(sdk.BigEndianToUint64(pendingPoolStartTimestamp))
}

// GetDepositKey provides the key to obtain a given subaccount's deposits for a given denom
func GetDepositKey(subaccountID common.Hash, denom string) []byte {
	return append(GetDepositKeyPrefixBySubaccountID(subaccountID), []byte(denom)...)
}

func GetDepositKeyPrefixBySubaccountID(subaccountID common.Hash) []byte {
	return append(DepositsPrefix, subaccountID.Bytes()...)
}

func ParseDepositStoreKey(key []byte) (subaccountID common.Hash, denom string) {
	subaccountEndIdx := common.HashLength
	subaccountID = common.BytesToHash(key[:subaccountEndIdx])
	denom = string(key[subaccountEndIdx:])
	return subaccountID, denom
}

// ParseDepositTransientStoreKey parses the deposit transient store key.
func ParseDepositTransientStoreKey(prefix, key []byte) (subaccountID common.Hash, denom string) {
	return ParseDepositStoreKey(key[len(prefix):])
}

// GetSubaccountTradeNonceKey provides the prefix to obtain a given subaccount's trade nonce.
func GetSubaccountTradeNonceKey(subaccountID common.Hash) []byte {
	return append(SubaccountTradeNoncePrefix, subaccountID.Bytes()...)
}

func GetSubaccountOrderbookMetadataKey(marketID, subaccountID common.Hash, isBuy bool) []byte {
	return append(SubaccountOrderbookMetadataPrefix, GetSubaccountOrderSuffix(marketID, subaccountID, isBuy)...)
}

func GetSubaccountMarketOrderIndicatorKey(marketID, subaccountID common.Hash) []byte {
	return append(SubaccountMarketOrderIndicatorPrefix, MarketSubaccountInfix(marketID, subaccountID)...)
}

func GetSubaccountLimitOrderIndicatorKey(marketID, subaccountID common.Hash) []byte {
	return append(SubaccountLimitOrderIndicatorPrefix, MarketSubaccountInfix(marketID, subaccountID)...)
}

// GetSubaccountTransientMarketOrderIndicatorByAccountKey produces the per-
// subaccount transient indicator key with layout
// `[SubaccountTransientMarketOrderIndicatorByAccountPrefix | subaccountID | marketID]`.
// Used by the per-subaccount index reader so iteration is target-bounded.
func GetSubaccountTransientMarketOrderIndicatorByAccountKey(subaccountID, marketID common.Hash) []byte {
	key := make([]byte, 0, len(SubaccountTransientMarketOrderIndicatorByAccountPrefix)+2*common.HashLength)
	key = append(key, SubaccountTransientMarketOrderIndicatorByAccountPrefix...)
	key = append(key, subaccountID.Bytes()...)
	key = append(key, marketID.Bytes()...)
	return key
}

// GetSubaccountTransientLimitOrderIndicatorByAccountKey produces the per-
// subaccount transient limit-indicator key with layout
// `[SubaccountTransientLimitOrderIndicatorByAccountPrefix | subaccountID | marketID]`.
func GetSubaccountTransientLimitOrderIndicatorByAccountKey(subaccountID, marketID common.Hash) []byte {
	key := make([]byte, 0, len(SubaccountTransientLimitOrderIndicatorByAccountPrefix)+2*common.HashLength)
	key = append(key, SubaccountTransientLimitOrderIndicatorByAccountPrefix...)
	key = append(key, subaccountID.Bytes()...)
	key = append(key, marketID.Bytes()...)
	return key
}

// SubaccountTransientMarketOrderIndicatorByAccountIterPrefix returns the
// iteration prefix for `[SubaccountTransientMarketOrderIndicatorByAccountPrefix | subaccountID]`,
// for iterating all marketIDs the given subaccount has placed transient
// market-order indicators for in the current block.
func SubaccountTransientMarketOrderIndicatorByAccountIterPrefix(subaccountID common.Hash) []byte {
	prefix := make([]byte, 0, len(SubaccountTransientMarketOrderIndicatorByAccountPrefix)+common.HashLength)
	prefix = append(prefix, SubaccountTransientMarketOrderIndicatorByAccountPrefix...)
	prefix = append(prefix, subaccountID.Bytes()...)
	return prefix
}

// SubaccountTransientLimitOrderIndicatorByAccountIterPrefix mirrors the market
// variant for limit-order indicators.
func SubaccountTransientLimitOrderIndicatorByAccountIterPrefix(subaccountID common.Hash) []byte {
	prefix := make([]byte, 0, len(SubaccountTransientLimitOrderIndicatorByAccountPrefix)+common.HashLength)
	prefix = append(prefix, SubaccountTransientLimitOrderIndicatorByAccountPrefix...)
	prefix = append(prefix, subaccountID.Bytes()...)
	return prefix
}

func GetSubaccountOrderSuffix(marketID, subaccountID common.Hash, isBuy bool) []byte {
	return append(MarketSubaccountInfix(marketID, subaccountID), getBoolPrefix(isBuy)...)
}

func GetSubaccountOrderKey(marketID, subaccountID common.Hash, isBuy bool, price math.LegacyDec, orderHash common.Hash) []byte {
	// TODO use copy for greater efficiency
	return append(append(GetSubaccountOrderPrefixByMarketSubaccountDirection(marketID, subaccountID, isBuy), []byte(GetPaddedPrice(price))...), orderHash.Bytes()...)
}

func GetDerivativeLimitOrdersBySubaccountPricePrefix(marketID, subaccountID common.Hash, isBuy bool) []byte {
	return append(DerivativeLimitOrdersBySubaccountPricePrefix, GetSubaccountOrderSuffix(marketID, subaccountID, isBuy)...)
}

func GetDerivativeLimitOrderBySubaccountPriceKey(
	marketID,
	subaccountID common.Hash,
	isBuy bool,
	price math.LegacyDec,
	orderHash common.Hash,
) []byte {
	return append(
		GetDerivativeLimitOrdersBySubaccountPricePrefix(marketID, subaccountID, isBuy),
		GetSubaccountOrderIterationKey(price, orderHash)...,
	)
}

func GetSubaccountDerivativeMarketOrderKey(
	marketID, subaccountID common.Hash, isBuy bool, price math.LegacyDec, orderHash common.Hash,
) []byte {
	prefix := GetSubaccountDerivativeMarketOrderPrefixByMarketSubaccountDirection(marketID, subaccountID, isBuy)
	return append(append(prefix, []byte(GetPaddedPrice(price))...), orderHash.Bytes()...)
}

func GetSubaccountOrderIterationKey(price math.LegacyDec, orderHash common.Hash) []byte {
	return append([]byte(GetPaddedPrice(price)), orderHash.Bytes()...)
}

func GetSubaccountOrderPrefixByMarketSubaccountDirection(marketID, subaccountID common.Hash, isBuy bool) []byte {
	return append(SubaccountOrderPrefix, append(MarketSubaccountInfix(marketID, subaccountID), getBoolPrefix(isBuy)...)...)
}

func GetSubaccountDerivativeMarketOrderPrefixByMarketSubaccountDirection(marketID, subaccountID common.Hash, isBuy bool) []byte {
	return append(SubaccountDerivativeMarketOrderPrefix, append(MarketSubaccountInfix(marketID, subaccountID), getBoolPrefix(isBuy)...)...)
}

func GetSubaccountMarketVolumeKey(subaccountID, marketID common.Hash) []byte {
	return append(SubaccountMarketVolumePrefix, SubaccountMarketInfix(subaccountID, marketID)...)
}

func GetMarketVolumeKey(marketID common.Hash) []byte {
	return append(MarketVolumePrefix, marketID.Bytes()...)
}

func GetSpotMarketKey(isEnabled bool) []byte {
	return append(SpotMarketsPrefix, getBoolPrefix(isEnabled)...)
}

func GetSpotMarketTransientMarketsKey(marketID common.Hash, isBuy bool) []byte {
	return append(SpotMarketsPrefix, MarketDirectionPrefix(marketID, isBuy)...)
}

func GetSpotOrderDenomIndexSubaccountDenomPrefix(
	indexPrefix []byte,
	subaccountID common.Hash,
	denom string,
) []byte {
	denomBytes := []byte(denom)
	key := make([]byte, 0, len(indexPrefix)+common.HashLength+2+len(denomBytes))
	key = append(key, indexPrefix...)
	key = append(key, subaccountID.Bytes()...)
	key = append(key, byte(len(denomBytes)>>8), byte(len(denomBytes)))
	key = append(key, denomBytes...)
	return key
}

func GetSpotOrderDenomIndexMarketSideKey(
	indexPrefix []byte,
	subaccountID common.Hash,
	denom string,
	marketID common.Hash,
	isBuy bool,
) []byte {
	key := GetSpotOrderDenomIndexSubaccountDenomPrefix(indexPrefix, subaccountID, denom)
	key = append(key, MarketDirectionPrefix(marketID, isBuy)...)
	return key
}

func GetSpotOrderDenomIndexMarketOrderKey(
	indexPrefix []byte,
	subaccountID common.Hash,
	denom string,
	marketID common.Hash,
	isBuy bool,
	orderHash common.Hash,
) []byte {
	key := GetSpotOrderDenomIndexMarketSideKey(indexPrefix, subaccountID, denom, marketID, isBuy)
	key = append(key, orderHash.Bytes()...)
	return key
}

func ParseSpotOrderDenomIndexMarketSideSuffix(key []byte) (marketID common.Hash, isBuy, ok bool) {
	if len(key) < common.HashLength+1 {
		return common.Hash{}, false, false
	}
	marketID = common.BytesToHash(key[:common.HashLength])
	isBuy = key[common.HashLength] == TrueByte
	return marketID, isBuy, true
}

type SpotOrderDenomIndexMarketOrderSuffix struct {
	MarketID  common.Hash
	IsBuy     bool
	OrderHash common.Hash
}

func ParseSpotOrderDenomIndexMarketOrderSuffix(key []byte) (SpotOrderDenomIndexMarketOrderSuffix, bool) {
	if len(key) < common.HashLength+1+common.HashLength {
		return SpotOrderDenomIndexMarketOrderSuffix{}, false
	}
	marketID, isBuy, ok := ParseSpotOrderDenomIndexMarketSideSuffix(key)
	if !ok {
		return SpotOrderDenomIndexMarketOrderSuffix{}, false
	}
	return SpotOrderDenomIndexMarketOrderSuffix{
		MarketID:  marketID,
		IsBuy:     isBuy,
		OrderHash: common.BytesToHash(key[common.HashLength+1 : common.HashLength+1+common.HashLength]),
	}, true
}

func GetDerivativeLimitTransientMarketsKeyPrefix(marketID common.Hash, isBuy bool) []byte {
	return append(DerivativeLimitOrderIndicatorPrefix, MarketDirectionPrefix(marketID, isBuy)...)
}

func GetDerivativeMarketTransientMarketsKey(marketID common.Hash, isBuy bool) []byte {
	return append(DerivativeMarketOrderIndicatorPrefix, MarketDirectionPrefix(marketID, isBuy)...)
}

func GetPaddedPrice(price math.LegacyDec) string {
	dec := decimal.NewFromBigInt(price.BigInt(), -18).StringFixed(PriceDecimalPlaces)
	return getPaddedPriceFromString(dec)
}

func getPaddedPriceFromString(price string) string {
	naturalPart, decimalPart, ok := strings.Cut(price, ".")
	if !ok {
		panic(fmt.Sprintf("invalid price string: %q", price))
	}
	return fmt.Sprintf("%032s.%s", naturalPart, decimalPart)
}

func GetPriceFromPaddedPrice(paddedPrice string) math.LegacyDec {
	priceString := strings.Trim(paddedPrice, "0")
	// remove the "." if there's no decimal component
	priceString = strings.TrimSuffix(priceString, ".")
	// edge case when no natural component, prepend 0
	if strings.HasPrefix(priceString, ".") {
		priceString = "0" + priceString
	}
	// If the string is empty after trimming, it represents zero
	if priceString == "" {
		priceString = "0"
	}
	return math.LegacyMustNewDecFromStr(priceString)
}

func GetLimitOrderByPriceKeyPrefix(marketID common.Hash, isBuy bool, price math.LegacyDec, orderHash common.Hash) []byte {
	return GetOrderByPriceKeyPrefix(marketID, isBuy, price, orderHash)
}

func GetSpotLimitOrderIndexPrefix(marketID common.Hash, isBuy bool, subaccountID common.Hash) []byte {
	return append(SpotLimitOrdersIndexPrefix, GetLimitOrderIndexSubaccountPrefix(marketID, isBuy, subaccountID)...)
}

func GetSpotLimitOrderIndexByAccountAddressPrefix(marketID common.Hash, isBuy bool, account sdk.AccAddress) []byte {
	return append(SpotLimitOrdersIndexPrefix, GetLimitOrderIndexAccountAddressPrefix(marketID, isBuy, account)...)
}

func GetDerivativeLimitOrderIndexPrefix(marketID common.Hash, isBuy bool, subaccountID common.Hash) []byte {
	return append(DerivativeLimitOrdersIndexPrefix, GetLimitOrderIndexSubaccountPrefix(marketID, isBuy, subaccountID)...)
}

func GetDerivativeLimitOrderIndexByAccountAddressPrefix(marketID common.Hash, isBuy bool, account sdk.AccAddress) []byte {
	return append(DerivativeLimitOrdersIndexPrefix, GetLimitOrderIndexAccountAddressPrefix(marketID, isBuy, account)...)
}

func GetLimitOrderIndexKey(marketID common.Hash, isBuy bool, subaccountID, orderHash common.Hash) []byte {
	return append(GetLimitOrderIndexSubaccountPrefix(marketID, isBuy, subaccountID), orderHash.Bytes()...)
}

func GetTransientLimitOrderIndexIteratorPrefix(marketID common.Hash, isBuy bool, subaccountID common.Hash) []byte {
	return append(SpotLimitOrdersIndexPrefix, GetLimitOrderIndexSubaccountPrefix(marketID, isBuy, subaccountID)...)
}

// GetLimitOrderIndexSubaccountPrefix returns a prefix containing marketID + isBuy + subaccountID
func GetLimitOrderIndexSubaccountPrefix(marketID common.Hash, isBuy bool, subaccountID common.Hash) []byte {
	return append(MarketDirectionPrefix(marketID, isBuy), subaccountID.Bytes()...)
}

// GetLimitOrderIndexAccountAddressPrefix returns a prefix containing marketID + isBuy + account
func GetLimitOrderIndexAccountAddressPrefix(marketID common.Hash, isBuy bool, account sdk.AccAddress) []byte {
	return append(MarketDirectionPrefix(marketID, isBuy), account.Bytes()...)
}

func GetOrderByPriceKeyPrefix(marketID common.Hash, isBuy bool, price math.LegacyDec, orderHash common.Hash) []byte {
	return append(append(MarketDirectionPrefix(marketID, isBuy), []byte(GetPaddedPrice(price))...), orderHash.Bytes()...)
}

func GetOrderByStringPriceKeyPrefix(marketID common.Hash, isBuy bool, price string, orderHash common.Hash) []byte {
	return append(append(MarketDirectionPrefix(marketID, isBuy), []byte(getPaddedPriceFromString(price))...), orderHash.Bytes()...)
}

func GetConditionalOrderByTriggerPriceKeyPrefix(marketID common.Hash, isHigher bool, triggerPrice math.LegacyDec, orderHash common.Hash) []byte {
	return append(append(MarketDirectionPrefix(marketID, isHigher), []byte(GetPaddedPrice(triggerPrice))...), orderHash.Bytes()...)
}

// SpotMarketDirectionPriceHashPrefix turns a marketID + direction + price + order hash to prefix used to get a spot order from the store.
func SpotMarketDirectionPriceHashPrefix(marketID common.Hash, isBuy bool, price math.LegacyDec, orderHash common.Hash) []byte {
	return append(append(MarketDirectionPrefix(marketID, isBuy), []byte(GetPaddedPrice(price))...), orderHash.Bytes()...)
}

func GetDerivativeMarketPrefix(isEnabled bool) []byte {
	return append(DerivativeMarketPrefix, getBoolPrefix(isEnabled)...)
}

func GetBinaryOptionsMarketPrefix(isEnabled bool) []byte {
	return append(BinaryOptionsMarketPrefix, getBoolPrefix(isEnabled)...)
}

func GetBinaryOptionsMarketKey(isEnabled bool, marketID common.Hash) []byte {
	return append(GetBinaryOptionsMarketPrefix(isEnabled), marketID.Bytes()...)
}

func getBoolPrefix(isEnabled bool) []byte {
	isEnabledByte := byte(0)
	if isEnabled {
		isEnabledByte = TrueByte
	}
	return []byte{isEnabledByte}
}

// OrdersByMarketDirectionPriceOrderHashPrefix turns a marketID + direction + price + order hash to prefix used to get an order from the store.
func OrdersByMarketDirectionPriceOrderHashPrefix(marketID, orderHash common.Hash, price *big.Int, isLong bool) []byte {
	return append(ordersByMarketDirectionPricePrefix(marketID, price, isLong), orderHash.Bytes()...)
}

// orderIndexByMarketDirectionSubaccountPrefix allows to obtain prefix of exchange against a particular marketID, direction and price
func ordersByMarketDirectionPricePrefix(marketID common.Hash, price *big.Int, isLong bool) []byte {
	return append(MarketDirectionPrefix(marketID, isLong), common.LeftPadBytes(price.Bytes(), 32)...)
}

// OrderIndexByMarketDirectionSubaccountOrderHashPrefix turns a marketID + direction + subaccountID + order hash to prefix used to get an order from the store.
func OrderIndexByMarketDirectionSubaccountOrderHashPrefix(marketID common.Hash, isLong bool, subaccountID, orderHash common.Hash) []byte {
	return append(OrderIndexByMarketDirectionSubaccountPrefix(marketID, subaccountID, isLong), orderHash.Bytes()...)
}

// OrderIndexByMarketDirectionSubaccountPrefix allows to obtain prefix of exchange against a particular marketID, subaccountID and direction
func OrderIndexByMarketDirectionSubaccountPrefix(marketID, subaccountID common.Hash, isLong bool) []byte {
	return append(MarketDirectionPrefix(marketID, isLong), subaccountID.Bytes()...)
}

const TrueByte byte = byte(1)
const FalseByte byte = byte(0)

func IsTrueByte(bz []byte) bool {
	return bytes.Equal(bz, []byte{TrueByte})
}

// MarketDirectionPrefix allows to obtain prefix against a particular marketID, direction
func MarketDirectionPrefix(marketID common.Hash, isLong bool) []byte {
	direction := byte(0)
	if isLong {
		direction = TrueByte
	}
	return append(marketID.Bytes(), direction)
}

// GetMarketIdDirectionFromTransientKey parses the marketID and direction from a transient Key.
func GetMarketIdDirectionFromTransientKey(key []byte) (marketID common.Hash, isBuy bool) {
	marketID = common.BytesToHash(key[:common.HashLength])
	isBuyByte := key[common.HashLength]
	return marketID, isBuyByte == TrueByte
}

// MarketSubaccountInfix provides the infix given a marketID and subaccountID
func MarketSubaccountInfix(marketID, subaccountID common.Hash) []byte {
	return append(marketID.Bytes(), subaccountID.Bytes()...)
}

// SubaccountMarketInfix provides the infix given a subaccountID and marketID
func SubaccountMarketInfix(subaccountID, marketID common.Hash) []byte {
	return append(subaccountID.Bytes(), marketID.Bytes()...)
}

// PositionIndexBySubaccountMarketPrefix provides the prefix key to obtain a position key for a given market and subaccount
func PositionIndexBySubaccountMarketPrefix(subaccountID, marketID common.Hash) []byte {
	return append(subaccountID.Bytes(), marketID.Bytes()...)
}

func ParsePositionTransientStoreKey(key []byte) (marketID, subaccountID common.Hash) {
	prefixLen := len(DerivativePositionsPrefix)
	marketIDEndIdx := common.HashLength + prefixLen
	marketID = common.BytesToHash(key[prefixLen:marketIDEndIdx])
	subaccountID = common.BytesToHash(key[marketIDEndIdx : marketIDEndIdx+common.HashLength])
	return marketID, subaccountID
}

func ParseMarketIDSubaccountIDDirectionSuffix(keySuffix []byte) (marketID, subaccountID common.Hash, isBuy bool) {
	marketIDEndIdx := common.HashLength
	marketID = common.BytesToHash(keySuffix[:marketIDEndIdx])
	subaccountID = common.BytesToHash(keySuffix[marketIDEndIdx : marketIDEndIdx+common.HashLength])
	isBuy = keySuffix[len(keySuffix)-1] == 1
	return marketID, subaccountID, isBuy
}

func GetSubaccountAndMarketIDFromPositionKey(key []byte) (subaccountID, marketID common.Hash) {
	subaccountOffsetLen := common.HashLength
	marketID = common.BytesToHash(key[:subaccountOffsetLen])
	subaccountID = common.BytesToHash(key[subaccountOffsetLen : subaccountOffsetLen+common.HashLength])

	return subaccountID, marketID
}

func GetSubaccountIDFromPositionKey(key []byte) (subaccountID common.Hash) {
	subaccountOffsetLen := common.HashLength
	subaccountID = common.BytesToHash(key[:subaccountOffsetLen])

	return subaccountID
}

func GetExpiryFuturesMarketInfoByTimestampKey(timestamp int64, marketID common.Hash) []byte {
	return append(ExpiryFuturesMarketInfoByTimestampPrefix, append(sdk.Uint64ToBigEndian(uint64(timestamp)), marketID.Bytes()...)...)
}

func GetBinaryOptionsMarketExpiryTimestampKey(timestamp int64, marketID common.Hash) []byte {
	return append(BinaryOptionsMarketExpiryTimestampPrefix, append(sdk.Uint64ToBigEndian(uint64(timestamp)), marketID.Bytes()...)...)
}

func GetBinaryOptionsMarketSettlementTimestampKey(timestamp int64, marketID common.Hash) []byte {
	return append(BinaryOptionsMarketSettlementTimestampPrefix, append(sdk.Uint64ToBigEndian(uint64(timestamp)), marketID.Bytes()...)...)
}

func GetMarketHistoricalTradeRecordsKey(marketID common.Hash) []byte {
	return append(MarketHistoricalTradeRecordsPrefix, marketID.Bytes()...)
}

func GetDenomDecimalsKey(denom string) []byte {
	return append(DenomDecimalsPrefix, []byte(denom)...)
}

func GetSpotOrderbookLevelsKey(marketID common.Hash, isBuy bool) []byte {
	return append(SpotOrderbookLevelsPrefix, MarketDirectionPrefix(marketID, isBuy)...)
}
func GetSpotOrderbookLevelsForPriceKey(marketID common.Hash, isBuy bool, price math.LegacyDec) []byte {
	return append(GetSpotOrderbookLevelsKey(marketID, isBuy), GetPaddedPrice(price)...)
}
func GetDerivativeOrderbookLevelsKey(marketID common.Hash, isBuy bool) []byte {
	return append(DerivativeOrderbookLevelsPrefix, MarketDirectionPrefix(marketID, isBuy)...)
}
func GetDerivativeOrderbookLevelsForPriceKey(marketID common.Hash, isBuy bool, price math.LegacyDec) []byte {
	return append(GetDerivativeOrderbookLevelsKey(marketID, isBuy), GetPaddedPrice(price)...)
}

const (
	quoteBookPriceBytesLen = 40
	quoteBookLocatorLen    = 1 + quoteBookPriceBytesLen + Uint64BytesLen
	quoteBookKeyLen        = 2*common.HashLength + quoteBookLocatorLen
)

// GetQuoteBookKey returns the key relative to QuoteBookPrefix. Within a market side,
// keys sort by best price first, then ascending sequence and quote hash.
func GetQuoteBookKey(marketID common.Hash, isBuy bool, price math.LegacyDec, sequence uint64, quoteHash common.Hash) ([]byte, error) {
	if price.IsNil() || !price.IsPositive() {
		return nil, ErrInvalidPrice
	}

	priceBytes := UnsignedDecToUnsignedDecBytes(price)
	if len(priceBytes) > quoteBookPriceBytesLen {
		return nil, ErrInvalidPrice
	}
	priceBytes = common.LeftPadBytes(priceBytes, quoteBookPriceBytesLen)
	if isBuy {
		for i := range priceBytes {
			priceBytes[i] = ^priceBytes[i]
		}
	}

	return slices.Concat(MarketDirectionPrefix(marketID, isBuy), priceBytes, sdk.Uint64ToBigEndian(sequence), quoteHash.Bytes()), nil
}

// ReadQuoteBookSequence reads the arrival sequence from a full book key or its market-side iterator suffix.
func ReadQuoteBookSequence(key []byte) (uint64, error) {
	if len(key) != quoteBookKeyLen && len(key) != quoteBookKeyLen-common.HashLength-1 {
		return 0, ErrInvalidState.Wrapf("invalid RFQ book key length %d", len(key))
	}
	end := len(key) - common.HashLength
	return binary.BigEndian.Uint64(key[end-Uint64BytesLen : end]), nil
}

// GetQuotesBySubaccountKey returns the quote index key relative to QuotesBySubaccountPrefix.
func GetQuotesBySubaccountKey(subaccountID, marketID, quoteHash common.Hash) []byte {
	return slices.Concat(subaccountID[:], marketID[:], quoteHash[:])
}

// GetQuoteExpiryKey returns the key relative to QuoteExpiryPrefix for a positive expiration height.
func GetQuoteExpiryKey(expirationHeight uint64, marketID, quoteHash, subaccountID common.Hash) []byte {
	return slices.Concat(sdk.Uint64ToBigEndian(expirationHeight), marketID[:], quoteHash[:], subaccountID[:])
}

// GetQuoteReplacementActivationKey returns the key relative to QuoteReplacementActivationPrefix.
// sourceKey is the key of the original quote relative to QuotesBySubaccountPrefix.
func GetQuoteReplacementActivationKey(activationHeight uint64, sourceKey []byte) []byte {
	return slices.Concat(sdk.Uint64ToBigEndian(activationHeight), sourceKey)
}

// GetQuoteBookLocator copies the side, sortable price, and sequence from a key relative to QuoteBookPrefix.
func GetQuoteBookLocator(bookKey []byte) ([]byte, error) {
	if len(bookKey) != quoteBookKeyLen {
		return nil, fmt.Errorf("invalid quote book key length %d, expected %d", len(bookKey), quoteBookKeyLen)
	}

	return slices.Clone(bookKey[common.HashLength : common.HashLength+quoteBookLocatorLen]), nil
}

// GetQuoteBookKeyFromLocator reconstructs a key relative to QuoteBookPrefix using the index key's market and quote hash.
func GetQuoteBookKeyFromLocator(marketID, quoteHash common.Hash, locator []byte) ([]byte, error) {
	if len(locator) != quoteBookLocatorLen {
		return nil, fmt.Errorf("invalid quote book locator length %d, expected %d", len(locator), quoteBookLocatorLen)
	}
	if locator[0] != FalseByte && locator[0] != TrueByte {
		return nil, fmt.Errorf("invalid quote book locator side %d", locator[0])
	}

	return slices.Concat(marketID[:], locator, quoteHash[:]), nil
}

func GetDerivativeReducingLimitOrdersKey(marketID common.Hash, isBuy bool) []byte {
	return append(DerivativeReducingLimitOrdersPrefix, MarketDirectionPrefix(marketID, isBuy)...)
}

func GetCrossMarginLastLiquidationBlockKey(subaccountID common.Hash, quoteDenom string) []byte {
	addrBytes := subaccountID.Bytes()
	denomBytes := []byte(quoteDenom)

	key := make([]byte, len(CrossMarginLastLiquidationBlockPrefix)+len(addrBytes)+len(denomBytes))
	n := copy(key, CrossMarginLastLiquidationBlockPrefix)
	n += copy(key[n:], addrBytes)
	copy(key[n:], denomBytes)
	return key
}

func GetSubaccountCrossOverrideCountKey(subaccountID common.Hash) []byte {
	key := make([]byte, len(SubaccountCrossOverrideCountPrefix)+common.HashLength)
	n := copy(key, SubaccountCrossOverrideCountPrefix)
	copy(key[n:], subaccountID.Bytes())
	return key
}

func GetSubaccountMarketRiskModeCountKey(subaccountID common.Hash) []byte {
	key := make([]byte, len(SubaccountMarketRiskModeCountPrefix)+common.HashLength)
	n := copy(key, SubaccountMarketRiskModeCountPrefix)
	copy(key[n:], subaccountID.Bytes())
	return key
}

func GetSubaccountMarketRiskModeKey(subaccountID, marketID common.Hash) []byte {
	key := make([]byte, len(SubaccountMarketRiskModePrefix)+2*common.HashLength)
	n := copy(key, SubaccountMarketRiskModePrefix)
	n += copy(key[n:], subaccountID.Bytes())
	copy(key[n:], marketID.Bytes())
	return key
}

// GetTransientCrossMarginRestingVanillaAdmissionKey returns the transient
// per-market-side durable cross-margin vanilla-maker admission counter key.
func GetTransientCrossMarginRestingVanillaAdmissionKey(marketID common.Hash, isBuy bool) []byte {
	key := make([]byte, 0, len(TransientCrossMarginRestingVanillaAdmissionPrefix)+common.HashLength+1)
	key = append(key, TransientCrossMarginRestingVanillaAdmissionPrefix...)
	key = append(key, MarketDirectionPrefix(marketID, isBuy)...)
	return key
}

func GetGrantAuthorizationKey(granter, grantee sdk.AccAddress) []byte {
	return append(GrantAuthorizationsPrefix, append(granter.Bytes(), grantee.Bytes()...)...)
}

func GetGrantAuthorizationIteratorPrefix(granter sdk.AccAddress) []byte {
	return append(GrantAuthorizationsPrefix, granter.Bytes()...)
}

func GetTotalGrantAmountKey(granter sdk.AccAddress) []byte {
	return append(TotalGrantAmountPrefix, granter.Bytes()...)
}

func GetActiveGrantKey(grantee sdk.AccAddress) []byte {
	return append(ActiveGrantPrefix, grantee.Bytes()...)
}

func GetFeeDiscountGrantGenerationKey(granter sdk.AccAddress) []byte {
	return append(FeeDiscountGrantGenerationPrefix, granter.Bytes()...)
}

func GetFeeDiscountAccountGrantGenerationKey(account sdk.AccAddress) []byte {
	return append(FeeDiscountAccountGrantGenerationPrefix, account.Bytes()...)
}

func GetLastValidGrantDelegationCheckTimeKey(granter sdk.AccAddress) []byte {
	return append(LastGranterDelegationCheckTimePrefix, granter.Bytes()...)
}

func GetDerivativeMarketBalanceKey(marketID common.Hash) []byte {
	return append(MarketBalanceKey, marketID.Bytes()...)
}

func GetOrderExpirationPrefix(blockNumber int64, marketID common.Hash) []byte {
	blockNumberBz := sdk.Uint64ToBigEndian(uint64(blockNumber))
	marketIDBz := marketID.Bytes()

	buf := make([]byte, 0, len(OrderExpirationsPrefix)+len(blockNumberBz)+len(marketIDBz))
	buf = append(buf, OrderExpirationsPrefix...)
	buf = append(buf, blockNumberBz...)
	buf = append(buf, marketIDBz...)

	return buf
}

func GetOrderExpirationMarketPrefix(blockNumber int64) []byte {
	blockNumberBz := sdk.Uint64ToBigEndian(uint64(blockNumber))

	buf := make([]byte, 0, len(OrderExpirationsPrefix)+len(blockNumberBz))
	buf = append(buf, OrderExpirationMarketsPrefix...)
	buf = append(buf, blockNumberBz...)

	return buf
}

// GetTransientAtomicPerpetualVwapKey returns the transient store key for atomic perpetual VWAP data for a market
func GetTransientAtomicPerpetualVwapKey(marketID common.Hash) []byte {
	return append(TransientAtomicPerpetualVwapPrefix, marketID.Bytes()...)
}

// GetTransientSyntheticPerpetualFundingVwapKey returns the transient store key for synthetic perpetual funding VWAP data for a market
func GetTransientSyntheticPerpetualFundingVwapKey(marketID common.Hash) []byte {
	return append(TransientSyntheticPerpetualFundingVwapPrefix, marketID.Bytes()...)
}
