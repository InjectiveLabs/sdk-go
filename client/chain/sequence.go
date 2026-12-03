package chain

import (
	"regexp"
	"strconv"
	"strings"

	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
)

// expectedSequenceRe matches the log of the ante handler's ErrWrongSequence:
// "account sequence mismatch, expected 5, got 6: incorrect account sequence".
var expectedSequenceRe = regexp.MustCompile(`account sequence mismatch, expected (\d+), got \d+`)

// isSequenceMismatch reports whether a broadcast failed because the tx was signed
// with the wrong account sequence. The mismatch shows up either as an error (the
// simulation step returns it) or, when simulation is off, as a SYNC broadcast
// response with code 32 and a nil error.
func isSequenceMismatch(res *txtypes.BroadcastTxResponse, err error) bool {
	if err != nil && strings.Contains(err.Error(), "account sequence mismatch") {
		return true
	}
	if res == nil || res.TxResponse == nil {
		return false
	}
	return res.TxResponse.Codespace == sdkerrors.RootCodespace &&
		res.TxResponse.Code == sdkerrors.ErrWrongSequence.ABCICode()
}

// expectedSequence returns the sequence the node asked for in a code 32 response.
// That number comes from the node's CheckTx state, so it counts txs still waiting
// in the mempool, unlike the committed sequence an account query returns.
func expectedSequence(res *txtypes.BroadcastTxResponse) (uint64, bool) {
	if res == nil || res.TxResponse == nil {
		return 0, false
	}
	m := expectedSequenceRe.FindStringSubmatch(res.TxResponse.RawLog)
	if m == nil {
		return 0, false
	}
	seq, err := strconv.ParseUint(m[1], 10, 64)
	if err != nil {
		return 0, false
	}
	return seq, true
}

// sequenceConsumed reports whether a broadcast used up the account sequence the
// tx was signed with, so the next tx must use the one after it.
//
// The sequence is not used up when the tx was never sent (it failed to build or
// to simulate), or when a SYNC broadcast was rejected by CheckTx: a tx that fails
// CheckTx never enters the mempool. A transport error is ambiguous, because the
// node may have received the tx, so it counts as used; if it was not, the next
// broadcast gets a sequence mismatch and the mismatch handling recovers.
// ASYNC broadcasts return before CheckTx, so they always count as used.
func sequenceConsumed(req *txtypes.BroadcastTxRequest, res *txtypes.BroadcastTxResponse, err error) bool {
	if req == nil {
		return false
	}
	if err != nil || req.Mode != txtypes.BroadcastMode_BROADCAST_MODE_SYNC || res == nil || res.TxResponse == nil {
		return true
	}
	code := res.TxResponse.Code
	if code == 0 {
		return true
	}
	// An identical tx is already in the mempool, so this sequence is taken.
	if res.TxResponse.Codespace == sdkerrors.RootCodespace && code == sdkerrors.ErrTxInMempoolCache.ABCICode() {
		return true
	}
	return false
}
