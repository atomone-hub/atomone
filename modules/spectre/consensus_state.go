package spectre

import (
	"math"

	clienttypes "github.com/cosmos/ibc-go/v10/modules/core/02-client/types"
	commitmenttypes "github.com/cosmos/ibc-go/v10/modules/core/23-commitment/types"
	"github.com/cosmos/ibc-go/v10/modules/core/exported"

	errorsmod "cosmossdk.io/errors"
)

var _ exported.ConsensusState = (*ConsensusState)(nil)

// nanosPerSecond is the conversion from the execution-payload timestamp,
// which Ethereum stores in seconds, to the nanosecond values IBC's
// GetTimestamp / GetClientTimestampAtHeight interface expects.
const nanosPerSecond = uint64(1_000_000_000)

// maxTimestampSeconds is the largest seconds value that can be converted
// to nanoseconds without wrapping a uint64. A stored value above this
// bound wraps in an unchecked multiplication and would make IBC treat an
// already-elapsed packet timeout as unexpired.
const maxTimestampSeconds = math.MaxUint64 / nanosPerSecond

// timestampToNanos converts a Unix timestamp in seconds to nanoseconds.
// Values that would overflow uint64 saturate at MaxUint64 so a previously
// stored overflowing consensus state fails closed (timeouts look elapsed)
// rather than wrapping to a small value.
func timestampToNanos(seconds uint64) uint64 {
	if seconds > maxTimestampSeconds {
		return math.MaxUint64
	}
	return seconds * nanosPerSecond
}

// validateTimestampSeconds rejects a zero or overflowing execution timestamp.
func validateTimestampSeconds(timestamp uint64) error {
	if timestamp == 0 {
		return errorsmod.Wrap(clienttypes.ErrInvalidConsensus, "timestamp must be non-zero")
	}
	if timestamp > maxTimestampSeconds {
		return errorsmod.Wrap(clienttypes.ErrInvalidConsensus, "timestamp overflows nanoseconds")
	}
	return nil
}

// ClientType returns the spectre client type.
func (ConsensusState) ClientType() string {
	return ModuleName
}

// GetRoot returns the execution state root of the finalized header as the
// commitment root.
func (cs *ConsensusState) GetRoot() exported.Root {
	return commitmenttypes.NewMerkleRoot(cs.StateRoot)
}

// GetTimestamp returns the execution timestamp of the finalized header in
// nanoseconds.
func (cs *ConsensusState) GetTimestamp() uint64 {
	return timestampToNanos(cs.Timestamp)
}

// ValidateBasic performs basic validation of the consensus state.
func (cs *ConsensusState) ValidateBasic() error {
	if cs.Slot == 0 {
		return errorsmod.Wrap(clienttypes.ErrInvalidConsensus, "slot must be non-zero")
	}
	if len(cs.StateRoot) != 32 {
		return errorsmod.Wrap(clienttypes.ErrInvalidConsensus, "state root must be 32 bytes")
	}
	if err := validateTimestampSeconds(cs.Timestamp); err != nil {
		return err
	}
	if err := validateSummarizedSyncCommittee(&cs.CurrentSyncCommittee); err != nil {
		return errorsmod.Wrap(err, "invalid current sync committee")
	}
	if cs.NextSyncCommittee != nil {
		if err := validateSummarizedSyncCommittee(cs.NextSyncCommittee); err != nil {
			return errorsmod.Wrap(err, "invalid next sync committee")
		}
	}
	return nil
}

// validateSummarizedSyncCommittee validates the committee summary fields.
func validateSummarizedSyncCommittee(sc *SummarizedSyncCommittee) error {
	if len(sc.PubkeysHash) != 32 {
		return errorsmod.Wrap(ErrInvalidSyncCommittee, "pubkeys hash must be 32 bytes")
	}
	if len(sc.AggregatePubkey) != blsPubkeySize {
		return errorsmod.Wrap(ErrInvalidSyncCommittee, "aggregate pubkey must be 48 bytes")
	}
	// The aggregate pubkey must deserialize to a valid G1 point.
	if _, err := parsePubkey(sc.AggregatePubkey); err != nil {
		return err
	}
	return nil
}
