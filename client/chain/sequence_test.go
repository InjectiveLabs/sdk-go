package chain

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	log "github.com/InjectiveLabs/suplog"
	sdkclient "github.com/cosmos/cosmos-sdk/client"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"google.golang.org/grpc"

	"github.com/InjectiveLabs/sdk-go/client/common"
)

// fakeTxService checks the account sequence of every broadcast tx the way the
// ante handler does in CheckTx, and records the sequences it receives.
type fakeTxService struct {
	txtypes.ServiceClient

	mu       sync.Mutex
	decoder  sdk.TxDecoder
	chainSeq uint64   // the sequence CheckTx expects next
	codes    []uint32 // codes to return for the next well-sequenced txs; 0 accepts the tx
	noLog    bool     // leave the "expected N" part out of code 32 logs
	simErr   error    // error to return from Simulate
	seen     []uint64 // sequences of all broadcast txs, in order
}

func (f *fakeTxService) Simulate(context.Context, *txtypes.SimulateRequest, ...grpc.CallOption) (*txtypes.SimulateResponse, error) {
	if f.simErr != nil {
		return nil, f.simErr
	}
	return &txtypes.SimulateResponse{GasInfo: &sdk.GasInfo{GasUsed: 100_000}}, nil
}

func (f *fakeTxService) BroadcastTx(_ context.Context, in *txtypes.BroadcastTxRequest, _ ...grpc.CallOption) (*txtypes.BroadcastTxResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	decoded, err := f.decoder(in.TxBytes)
	if err != nil {
		return nil, err
	}
	sigs, err := decoded.(authsigning.SigVerifiableTx).GetSignaturesV2()
	if err != nil {
		return nil, err
	}
	seq := sigs[0].Sequence
	f.seen = append(f.seen, seq)

	if seq != f.chainSeq {
		rawLog := "incorrect account sequence"
		if !f.noLog {
			rawLog = fmt.Sprintf("account sequence mismatch, expected %d, got %d: incorrect account sequence", f.chainSeq, seq)
		}
		return response(sdkerrors.ErrWrongSequence.ABCICode(), rawLog), nil
	}
	if len(f.codes) > 0 {
		code := f.codes[0]
		f.codes = f.codes[1:]
		if code != 0 {
			// CheckTx failed, so the tx never reached the mempool and the sequence is still free.
			return response(code, "rejected by CheckTx"), nil
		}
	}
	f.chainSeq++
	return response(0, ""), nil
}

func response(code uint32, rawLog string) *txtypes.BroadcastTxResponse {
	return &txtypes.BroadcastTxResponse{TxResponse: &sdk.TxResponse{Code: code, Codespace: sdkerrors.RootCodespace, RawLog: rawLog}}
}

// testClientContext returns a client context with an in-memory key, plus a fake
// tx service whose chain sequence starts at chainSeq.
func testClientContext(t *testing.T, simulate bool, chainSeq uint64) (sdkclient.Context, *fakeTxService) {
	t.Helper()
	addr, kb, err := InitCosmosKeyring("", "injectived", "memory", "", "",
		"5d386fbdbf11f1141010f81a46b40f94887367562bd33b452bbaa6ce1cd1381e", false)
	if err != nil {
		t.Fatal(err)
	}
	clientCtx, err := NewClientContext("injective-777", addr.String(), kb)
	if err != nil {
		t.Fatal(err)
	}
	clientCtx = clientCtx.
		WithSimulation(simulate).
		WithAccountRetriever(sdkclient.MockAccountRetriever{ReturnAccNum: 1, ReturnAccSeq: chainSeq})
	return clientCtx, &fakeTxService{decoder: clientCtx.TxConfig.TxDecoder(), chainSeq: chainSeq}
}

func newSequenceTestClientV2(t *testing.T, simulate bool, chainSeq, localSeq uint64) (*chainClientV2, *fakeTxService) {
	t.Helper()
	clientCtx, fake := testClientContext(t, simulate, chainSeq)
	return &chainClientV2{
		ctx:       clientCtx,
		network:   common.Network{ChainCookieAssistant: &common.DisabledCookieAssistant{}},
		opts:      common.DefaultClientOptions(),
		logger:    log.WithField("test", t.Name()),
		txFactory: NewTxFactory(clientCtx).WithGas(200_000).WithGasPrices("160000000inj"),
		syncMux:   new(sync.Mutex),
		txClient:  fake,
		accNum:    1,
		accSeq:    localSeq,
		canSign:   true,
	}, fake
}

func newSequenceTestClientV1(t *testing.T, simulate bool, chainSeq, localSeq uint64) (*chainClient, *fakeTxService) {
	t.Helper()
	clientCtx, fake := testClientContext(t, simulate, chainSeq)
	return &chainClient{
		ctx:       clientCtx,
		network:   common.Network{ChainCookieAssistant: &common.DisabledCookieAssistant{}},
		opts:      common.DefaultClientOptions(),
		logger:    log.WithField("test", t.Name()),
		txFactory: NewTxFactory(clientCtx).WithGas(200_000).WithGasPrices("160000000inj"),
		syncMux:   new(sync.Mutex),
		txClient:  fake,
		accNum:    1,
		accSeq:    localSeq,
		canSign:   true,
	}, fake
}

func bankSend(clientCtx sdkclient.Context) sdk.Msg {
	from := clientCtx.GetFromAddress()
	return banktypes.NewMsgSend(from, from, sdk.NewCoins(sdk.NewInt64Coin("inj", 1)))
}

type broadcastFunc func(mode txtypes.BroadcastMode) (*txtypes.BroadcastTxResponse, error)

// Every BroadcastMsg variant must behave the same way, so each test runs against all of them.
type variantSetup func(t *testing.T) (broadcastFunc, *fakeTxService, func() uint64)

func broadcastVariants(simulate bool, chainSeq, localSeq uint64) map[string]variantSetup {
	return map[string]variantSetup{
		"v2/BroadcastMsg": func(t *testing.T) (broadcastFunc, *fakeTxService, func() uint64) {
			c, fake := newSequenceTestClientV2(t, simulate, chainSeq, localSeq)
			return func(mode txtypes.BroadcastMode) (*txtypes.BroadcastTxResponse, error) {
				_, res, err := c.BroadcastMsg(context.Background(), mode, bankSend(c.ctx))
				return res, err
			}, fake, func() uint64 { return c.accSeq }
		},
		"v1/BroadcastMsg": func(t *testing.T) (broadcastFunc, *fakeTxService, func() uint64) {
			c, fake := newSequenceTestClientV1(t, simulate, chainSeq, localSeq)
			return func(mode txtypes.BroadcastMode) (*txtypes.BroadcastTxResponse, error) {
				_, res, err := c.BroadcastMsg(mode, bankSend(c.ctx))
				return res, err
			}, fake, func() uint64 { return c.accSeq }
		},
		"v1/BroadcastMsgWithContext": func(t *testing.T) (broadcastFunc, *fakeTxService, func() uint64) {
			c, fake := newSequenceTestClientV1(t, simulate, chainSeq, localSeq)
			return func(mode txtypes.BroadcastMode) (*txtypes.BroadcastTxResponse, error) {
				_, res, err := c.BroadcastMsgWithContext(context.Background(), mode, bankSend(c.ctx))
				return res, err
			}, fake, func() uint64 { return c.accSeq }
		},
	}
}

const syncMode = txtypes.BroadcastMode_BROADCAST_MODE_SYNC

func mustCode(t *testing.T, res *txtypes.BroadcastTxResponse, err error, want uint32) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.TxResponse.Code != want {
		t.Fatalf("code = %d (%s), want %d", res.TxResponse.Code, res.TxResponse.RawLog, want)
	}
}

// A tx rejected by CheckTx does not use up its sequence, so the next tx must reuse it.
// Before the fix the local sequence moved on anyway and, without simulation, every
// later tx failed with code 32 until the client was restarted.
func TestBroadcastMsg_CheckTxRejectionDoesNotSkipSequence(t *testing.T) {
	for name, setup := range broadcastVariants(false, 5, 5) {
		t.Run(name, func(t *testing.T) {
			broadcast, fake, _ := setup(t)
			fake.codes = []uint32{sdkerrors.ErrInsufficientFunds.ABCICode()}

			res, err := broadcast(syncMode)
			mustCode(t, res, err, sdkerrors.ErrInsufficientFunds.ABCICode())

			for i := 0; i < 3; i++ {
				res, err = broadcast(syncMode)
				mustCode(t, res, err, 0)
			}
			if want := []uint64{5, 5, 6, 7}; !reflect.DeepEqual(fake.seen, want) {
				t.Fatalf("sequences sent = %v, want %v", fake.seen, want)
			}
		})
	}
}

// Without simulation a wrong sequence comes back as a code 32 response, not an
// error. The client must resync to the sequence the node asked for and retry once.
func TestBroadcastMsg_RecoversFromSequenceMismatchResponse(t *testing.T) {
	for name, setup := range broadcastVariants(false, 5, 9) {
		t.Run(name, func(t *testing.T) {
			broadcast, fake, accSeq := setup(t)

			res, err := broadcast(syncMode)
			mustCode(t, res, err, 0)

			if want := []uint64{9, 5}; !reflect.DeepEqual(fake.seen, want) {
				t.Fatalf("sequences sent = %v, want %v", fake.seen, want)
			}
			if got := accSeq(); got != 6 {
				t.Fatalf("local sequence = %d, want 6", got)
			}
		})
	}
}

// When the code 32 log does not say which sequence the node expects, the client
// falls back to the account query.
func TestBroadcastMsg_SequenceMismatchWithoutLogUsesAccountQuery(t *testing.T) {
	for name, setup := range broadcastVariants(false, 5, 9) {
		t.Run(name, func(t *testing.T) {
			broadcast, fake, _ := setup(t)
			fake.noLog = true

			res, err := broadcast(syncMode)
			mustCode(t, res, err, 0)

			if want := []uint64{9, 5}; !reflect.DeepEqual(fake.seen, want) {
				t.Fatalf("sequences sent = %v, want %v", fake.seen, want)
			}
		})
	}
}

// A tx that fails to build (here, simulation fails) is never sent, so its sequence stays free.
func TestBroadcastMsg_BuildFailureDoesNotSkipSequence(t *testing.T) {
	for name, setup := range broadcastVariants(true, 5, 5) {
		t.Run(name, func(t *testing.T) {
			broadcast, fake, accSeq := setup(t)
			fake.simErr = errors.New("insufficient funds")

			if _, err := broadcast(syncMode); err == nil {
				t.Fatal("expected an error when simulation fails")
			}
			if got := accSeq(); got != 5 {
				t.Fatalf("local sequence after failed build = %d, want 5", got)
			}

			fake.simErr = nil
			res, err := broadcast(syncMode)
			mustCode(t, res, err, 0)
			if want := []uint64{5}; !reflect.DeepEqual(fake.seen, want) {
				t.Fatalf("sequences sent = %v, want %v", fake.seen, want)
			}
		})
	}
}

// "tx already in mempool" means an identical tx holds the sequence, so it stays used.
func TestBroadcastMsg_TxAlreadyInMempoolKeepsSequence(t *testing.T) {
	for name, setup := range broadcastVariants(false, 5, 5) {
		t.Run(name, func(t *testing.T) {
			broadcast, fake, accSeq := setup(t)
			fake.codes = []uint32{sdkerrors.ErrTxInMempoolCache.ABCICode()}

			res, err := broadcast(syncMode)
			mustCode(t, res, err, sdkerrors.ErrTxInMempoolCache.ABCICode())
			if got := accSeq(); got != 6 {
				t.Fatalf("local sequence = %d, want 6", got)
			}
		})
	}
}

func TestSequenceConsumed(t *testing.T) {
	syncReq := &txtypes.BroadcastTxRequest{Mode: txtypes.BroadcastMode_BROADCAST_MODE_SYNC}
	asyncReq := &txtypes.BroadcastTxRequest{Mode: txtypes.BroadcastMode_BROADCAST_MODE_ASYNC}
	transportErr := errors.New("connection reset")

	tests := []struct {
		name string
		req  *txtypes.BroadcastTxRequest
		res  *txtypes.BroadcastTxResponse
		err  error
		want bool
	}{
		{"not sent", nil, nil, errors.New("failed to build signed Tx"), false},
		{"sync accepted", syncReq, response(0, ""), nil, true},
		{"sync rejected by CheckTx", syncReq, response(sdkerrors.ErrInsufficientFee.ABCICode(), ""), nil, false},
		{"sync wrong sequence", syncReq, response(sdkerrors.ErrWrongSequence.ABCICode(), ""), nil, false},
		{"sync already in mempool", syncReq, response(sdkerrors.ErrTxInMempoolCache.ABCICode(), ""), nil, true},
		{"sync transport error", syncReq, nil, transportErr, true},
		{"async", asyncReq, response(0, ""), nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sequenceConsumed(tt.req, tt.res, tt.err); got != tt.want {
				t.Fatalf("sequenceConsumed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExpectedSequence(t *testing.T) {
	seq, ok := expectedSequence(response(32, "account sequence mismatch, expected 42, got 40: incorrect account sequence"))
	if !ok || seq != 42 {
		t.Fatalf("expectedSequence = %d, %v; want 42, true", seq, ok)
	}
	if _, ok := expectedSequence(response(32, "incorrect account sequence")); ok {
		t.Fatal("expectedSequence parsed a log without a sequence")
	}
	if _, ok := expectedSequence(nil); ok {
		t.Fatal("expectedSequence parsed a nil response")
	}
}
