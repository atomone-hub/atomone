package spectre

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/cosmos/cosmos-sdk/runtime"
	clienttypes "github.com/cosmos/ibc-go/v10/modules/core/02-client/types"
)

// TestTimestampConversionBounds covers the seconds-to-nanoseconds conversion
// at the values that ValidateBasic and GetTimestamp must handle: zero, the
// maximum safe seconds value, the first overflowing value, and a typical
// in-range fixture timestamp.
func TestTimestampConversionBounds(t *testing.T) {
	tests := []struct {
		name      string
		seconds   uint64
		wantNanos uint64
		wantValid bool
	}{
		{"zero", 0, 0, false},
		{"max safe", maxTimestampSeconds, maxTimestampSeconds * nanosPerSecond, true},
		{"first overflowing", maxTimestampSeconds + 1, math.MaxUint64, false},
		{"typical", 1_750_441_711, 1_750_441_711 * nanosPerSecond, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.wantNanos, timestampToNanos(tc.seconds))
			cs := &ConsensusState{Timestamp: tc.seconds}
			require.Equal(t, tc.wantNanos, cs.GetTimestamp())
			err := validateTimestampSeconds(tc.seconds)
			if tc.wantValid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				require.ErrorIs(t, err, clienttypes.ErrInvalidConsensus)
			}
		})
	}
}

func TestComputeTimestampAtSlotMatchesFixture(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	initial := rawJSON(fixture.Steps[0].Data)
	cs := decodeClientState(initial["client_state"])
	cons := decodeConsensusState(initial["consensus_state"])

	got, err := cs.computeTimestampAtSlot(cons.Slot)
	require.NoError(t, err)
	require.Equal(t, cons.Timestamp, got)
	require.NoError(t, cs.validateTimestampAtSlot(cons.Slot, cons.Timestamp))
}

func TestInitializeRejectsUnsafeTimestamps(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	initial := rawJSON(fixture.Steps[0].Data)

	tests := []struct {
		name    string
		mut     func(cons *ConsensusState)
		wantErr error
	}{
		{"zero timestamp", func(cons *ConsensusState) { cons.Timestamp = 0 }, clienttypes.ErrInvalidConsensus},
		{"overflowing timestamp", func(cons *ConsensusState) { cons.Timestamp = maxTimestampSeconds + 1 }, clienttypes.ErrInvalidConsensus},
		{"timestamp not matching slot", func(cons *ConsensusState) { cons.Timestamp++ }, ErrInvalidHeader},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cs := decodeClientState(initial["client_state"])
			cons := decodeConsensusState(initial["consensus_state"])
			tc.mut(cons)

			ctx, storeKey := setupTestApp(t, time.Unix(1, 0))
			module := NewLightClientModule(getTestCodec(), clienttypes.NewStoreProvider(runtime.NewKVStoreService(storeKey)))
			csBz, err := cs.Marshal()
			require.NoError(t, err)
			consBz, err := cons.Marshal()
			require.NoError(t, err)
			require.ErrorIs(t, module.Initialize(ctx, "spectre-0", csBz, consBz), tc.wantErr)
		})
	}
}

func TestUpdatePathRejectsUnsafeTimestamps(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	runner := newFixtureRunner(t, fixture)
	header := decodeRelayerMessages(t, fixture.Steps[1].Data).headers[0].toProto()
	require.NotNil(t, header.ConsensusUpdate.FinalizedHeader.Execution, "fixture header is pre-Gloas")
	trusted := runner.consStates[header.TrustedSlot]
	execTs := header.ConsensusUpdate.FinalizedHeader.Execution.Timestamp

	t.Run("overflowing timestamp", func(t *testing.T) {
		h := cloneHeader(t, header)
		h.ConsensusUpdate.FinalizedHeader.Execution.Timestamp = maxTimestampSeconds + 1
		_, _, err := runner.clientState.updateConsensusState(trusted, h)
		require.ErrorIs(t, err, clienttypes.ErrInvalidConsensus)
		require.Error(t, runner.clientState.verifyHeader(trusted, execTs+1000, h))
	})

	t.Run("timestamp not matching slot", func(t *testing.T) {
		h := cloneHeader(t, header)
		h.ConsensusUpdate.FinalizedHeader.Execution.Timestamp = execTs + 1
		_, _, err := runner.clientState.updateConsensusState(trusted, h)
		require.ErrorIs(t, err, ErrInvalidHeader)
	})

	t.Run("backward timestamp", func(t *testing.T) {
		// The header's execution timestamp is slot-correct. Raising the stored
		// timestamp above it isolates the monotonicity check from the
		// slot-to-time check.
		prev := *trusted
		prev.Timestamp = execTs + 1
		_, _, err := runner.clientState.updateConsensusState(&prev, header)
		require.ErrorIs(t, err, ErrInvalidHeader)
		require.Contains(t, err.Error(), "precedes stored timestamp")
	})

	t.Run("valid header is accepted", func(t *testing.T) {
		newCons, newClient, err := runner.clientState.updateConsensusState(trusted, header)
		require.NoError(t, err)
		require.Equal(t, execTs, newCons.Timestamp)
		require.NotNil(t, newClient)
		require.NoError(t, newCons.ValidateBasic())
	})
}
