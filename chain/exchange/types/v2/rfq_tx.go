package v2

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
)

// MaxTxAuthzDepth bounds the nesting depth of MsgExec trees.
const MaxTxAuthzDepth = 50

// RFQTxClass identifies the Phase 1 trading class of a transaction.
type RFQTxClass uint8

const (
	RFQTxClassNone RFQTxClass = iota
	RFQTxClassUpdate
	RFQTxClassTake
	RFQTxClassMixed
)

const rfqTxOrdinaryLeaf RFQTxClass = 1 << 2

// RFQTxUpdate records an update leaf and its enclosing authz execution, if any.
type RFQTxUpdate struct {
	Msg     *MsgUpdateQuotes
	Depth   int
	Grantee string
}

// RFQTxClassifier accumulates message classes when walking a transaction's leaves.
type RFQTxClassifier struct {
	Updates         []RFQTxUpdate
	classes         RFQTxClass
	requiresEnabled bool
}

// AddLeaf records one message after any enclosing MsgExec is unpacked.
func (c *RFQTxClassifier) AddLeaf(msg sdk.Msg, depth int, grantee string) {
	switch msg := msg.(type) {
	case *MsgUpdateQuotes:
		c.Updates = append(c.Updates, RFQTxUpdate{Msg: msg, Depth: depth, Grantee: grantee})
		c.classes |= RFQTxClassUpdate
		c.requiresEnabled = c.requiresEnabled || !msg.IsCancelOnly()
	case *MsgTakeQuotes:
		c.classes |= RFQTxClassTake
		c.requiresEnabled = true
	default:
		c.classes |= rfqTxOrdinaryLeaf
	}
}

// Class returns the transaction class. RFQ trading messages may only share a
// transaction with trading messages of the same class.
func (c RFQTxClassifier) Class() RFQTxClass {
	switch c.classes {
	case 0, rfqTxOrdinaryLeaf:
		return RFQTxClassNone
	case RFQTxClassUpdate, RFQTxClassTake:
		return c.classes
	default:
		return RFQTxClassMixed
	}
}

// RequiresEnabled reports whether any RFQ leaf requires the feature to be enabled.
func (c RFQTxClassifier) RequiresEnabled() bool {
	return c.requiresEnabled
}

// ClassifyRFQTx classifies decoded transaction messages. An unreadable or
// over-deep MsgExec tree fails ante and has no executable RFQ class.
func ClassifyRFQTx(msgs []sdk.Msg) RFQTxClass {
	return ClassifyRFQTxMessages(msgs).Class()
}

// ClassifyRFQTxMessages returns the classification and updates from one message walk.
// An unreadable or over-deep MsgExec tree has no executable RFQ class.
func ClassifyRFQTxMessages(msgs []sdk.Msg) RFQTxClassifier {
	var classifier RFQTxClassifier
	if !classifier.addTree(msgs, 0, "") {
		return RFQTxClassifier{}
	}
	return classifier
}

func (c *RFQTxClassifier) addTree(msgs []sdk.Msg, depth int, grantee string) bool {
	if depth >= MaxTxAuthzDepth {
		return false
	}
	for _, msg := range msgs {
		if exec, ok := msg.(*authz.MsgExec); ok {
			inner, err := exec.GetMessages()
			if err != nil || !c.addTree(inner, depth+1, exec.Grantee) {
				return false
			}
			continue
		}
		c.AddLeaf(msg, depth, grantee)
	}
	return true
}

type rfqTxClassKey struct{}

// WithRFQTxClass attaches the class verified by ante to the execution context.
func WithRFQTxClass(ctx sdk.Context, class RFQTxClass) sdk.Context {
	return ctx.WithValue(rfqTxClassKey{}, class)
}

// RFQTxClassFromContext returns the class verified for the enclosing transaction.
func RFQTxClassFromContext(ctx sdk.Context) RFQTxClass {
	class, ok := ctx.Value(rfqTxClassKey{}).(RFQTxClass)
	if !ok {
		return RFQTxClassNone
	}
	return class
}
