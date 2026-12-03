package chain

import (
	"regexp"
	"strconv"

	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
)

var (
	// expectedSequenceRe matches the log of the ante handler's ErrWrongSequence:
	// "account sequence mismatch, expected 5, got 6: incorrect account sequence".
	expectedSequenceRe = regexp.MustCompile(`account sequence mismatch, expected (\d+), got \d+`)

	// checkTxRejectedRe matches the error Injective's CometBFT returns from
	// broadcast_tx_sync when CheckTx rejects a tx, instead of a response with a code:
	// "broadcast error on transaction validation: tx <hash> is invalid: code=13, data=, log='...', codespace='sdk'".
	checkTxRejectedRe = regexp.MustCompile(`broadcast error on transaction validation: tx \w+ is invalid: code=(\d+), data=.*, codespace='([^']*)'`)
)

// checkTxResult is the CheckTx outcome of a SYNC broadcast.
type checkTxResult struct {
	code      uint32
	codespace string
	log       string
}

// checkTxOutcome returns the CheckTx outcome of a SYNC broadcast, read from the
// response or, for nodes that report a rejection as an error, from the error. It
// returns false when the outcome is unknown, e.g. after a transport error.
func checkTxOutcome(res *txtypes.BroadcastTxResponse, err error) (checkTxResult, bool) {
	if err != nil {
		m := checkTxRejectedRe.FindStringSubmatch(err.Error())
		if m == nil {
			return checkTxResult{}, false
		}
		code, perr := strconv.ParseUint(m[1], 10, 32)
		if perr != nil {
			return checkTxResult{}, false
		}
		return checkTxResult{code: uint32(code), codespace: m[2], log: err.Error()}, true
	}
	if res == nil || res.TxResponse == nil {
		return checkTxResult{}, false
	}
	return checkTxResult{code: res.TxResponse.Code, codespace: res.TxResponse.Codespace, log: res.TxResponse.RawLog}, true
}

func (r checkTxResult) is(err interface{ ABCICode() uint32 }) bool {
	return r.codespace == sdkerrors.RootCodespace && r.code == err.ABCICode()
}

// isSequenceMismatch reports whether a broadcast failed because the tx was signed
// with the wrong account sequence. Depending on where it is caught, the mismatch
// is an error from the simulation step, a CheckTx error (Injective nodes), or a
// SYNC broadcast response with code 32 and a nil error.
func isSequenceMismatch(res *txtypes.BroadcastTxResponse, err error) bool {
	if err != nil && expectedSequenceRe.MatchString(err.Error()) {
		return true
	}
	r, ok := checkTxOutcome(res, err)
	return ok && r.is(sdkerrors.ErrWrongSequence)
}

// expectedSequence returns the sequence the node asked for when it reported a
// sequence mismatch. That number comes from the node's CheckTx state, so it counts
// txs still waiting in the mempool, unlike the committed sequence an account
// query returns.
func expectedSequence(res *txtypes.BroadcastTxResponse, err error) (uint64, bool) {
	var text string
	switch {
	case err != nil:
		text = err.Error()
	case res != nil && res.TxResponse != nil:
		text = res.TxResponse.RawLog
	}
	m := expectedSequenceRe.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	seq, perr := strconv.ParseUint(m[1], 10, 64)
	if perr != nil {
		return 0, false
	}
	return seq, true
}

// sequenceConsumed reports whether a broadcast used up the account sequence the
// tx was signed with, so the next tx must use the one after it.
//
// The sequence is not used up when the tx was never sent (it failed to build or
// to simulate), or when a SYNC broadcast was rejected by CheckTx: a tx that fails
// CheckTx never enters the mempool. Any other error is ambiguous, because the node
// may have received the tx, so it counts as used; if it was not, the next
// broadcast gets a sequence mismatch and the mismatch handling recovers.
// ASYNC broadcasts return before CheckTx, so they always count as used.
func sequenceConsumed(req *txtypes.BroadcastTxRequest, res *txtypes.BroadcastTxResponse, err error) bool {
	if req == nil {
		return false
	}
	if req.Mode != txtypes.BroadcastMode_BROADCAST_MODE_SYNC {
		return true
	}
	r, ok := checkTxOutcome(res, err)
	if !ok {
		return true
	}
	// "tx already in mempool" means an identical tx already holds this sequence.
	return r.code == 0 || r.is(sdkerrors.ErrTxInMempoolCache)
}
