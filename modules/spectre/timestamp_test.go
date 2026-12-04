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
		mut     func(cs *ClientState, cons *ConsensusState)
		wantErr error
	}{
		{"zero timestamp", func(_ *ClientState, cons *ConsensusState) { cons.Timestamp = 0 }, clienttypes.ErrInvalidConsensus},
		{"overflowing timestamp", func(_ *ClientState, cons *ConsensusState) { cons.Timestamp = maxTimestampSeconds + 1 }, clienttypes.ErrInvalidConsensus},
		{"off-grid timestamp", func(_ *ClientState, cons *ConsensusState) { cons.Timestamp++ }, ErrInvalidHeader},
		{"timestamp after beacon slot", func(cs *ClientState, cons *ConsensusState) {
			next, err := cs.computeTimestampAtSlot(cons.Slot + 1)
			require.NoError(t, err)
			cons.Timestamp = next
		}, ErrInvalidHeader},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cs := decodeClientState(initial["client_state"])
			cons := decodeConsensusState(initial["consensus_state"])
			tc.mut(cs, cons)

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

func TestInitializeAcceptsParentSlotTimestamp(t *testing.T) {
	// Initialize uses the relaxed rule, so a timestamp that belongs to the
	// parent slot (as on a Gloas client) is accepted.
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	initial := rawJSON(fixture.Steps[0].Data)
	cs := decodeClientState(initial["client_state"])
	cons := decodeConsensusState(initial["consensus_state"])
	parent, err := cs.computeTimestampAtSlot(cons.Slot - 1)
	require.NoError(t, err)
	cons.Timestamp = parent

	ctx, storeKey := setupTestApp(t, time.Unix(1, 0))
	module := NewLightClientModule(getTestCodec(), clienttypes.NewStoreProvider(runtime.NewKVStoreService(storeKey)))
	csBz, err := cs.Marshal()
	require.NoError(t, err)
	consBz, err := cons.Marshal()
	require.NoError(t, err)
	require.NoError(t, module.Initialize(ctx, "spectre-0", csBz, consBz))
}

func TestUpdatePathRejectsUnsafeTimestamps(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	runner := newFixtureRunner(t, fixture)
	header := decodeRelayerMessages(t, fixture.Steps[1].Data).headers[0].toProto()
	require.NotNil(t, header.ConsensusUpdate.FinalizedHeader.Execution, "fixture header is pre-Gloas")
	trusted := runner.consStates[header.TrustedSlot]
	execTs := header.ConsensusUpdate.FinalizedHeader.Execution.Timestamp
	finalizedSlot := header.ConsensusUpdate.FinalizedHeader.Beacon.Slot

	t.Run("overflowing timestamp", func(t *testing.T) {
		h := cloneHeader(t, header)
		h.ConsensusUpdate.FinalizedHeader.Execution.Timestamp = maxTimestampSeconds + 1
		_, _, err := runner.clientState.updateConsensusState(trusted, h)
		require.ErrorIs(t, err, clienttypes.ErrInvalidConsensus)
		require.Error(t, runner.clientState.verifyHeader(trusted, execTs+1000, h))
	})

	t.Run("off-grid timestamp", func(t *testing.T) {
		h := cloneHeader(t, header)
		h.ConsensusUpdate.FinalizedHeader.Execution.Timestamp = execTs + 1
		_, _, err := runner.clientState.updateConsensusState(trusted, h)
		require.ErrorIs(t, err, ErrInvalidHeader)
	})

	t.Run("timestamp after beacon slot", func(t *testing.T) {
		h := cloneHeader(t, header)
		next, err := runner.clientState.computeTimestampAtSlot(finalizedSlot + 1)
		require.NoError(t, err)
		h.ConsensusUpdate.FinalizedHeader.Execution.Timestamp = next
		_, _, err = runner.clientState.updateConsensusState(trusted, h)
		require.ErrorIs(t, err, ErrInvalidHeader)
	})

	t.Run("pre-Gloas rejects parent-slot timestamp", func(t *testing.T) {
		// The fixture is pre-Gloas, so updates still require exact equality
		// with the finalized beacon slot, not the relaxed at-or-before rule.
		h := cloneHeader(t, header)
		parent, err := runner.clientState.computeTimestampAtSlot(finalizedSlot - 1)
		require.NoError(t, err)
		h.ConsensusUpdate.FinalizedHeader.Execution.Timestamp = parent
		_, _, err = runner.clientState.updateConsensusState(trusted, h)
		require.ErrorIs(t, err, ErrInvalidHeader)
		require.Contains(t, err.Error(), "does not match slot")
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

// sepoliaSpectre1Client is the live spectre-1 client on atomone-devnet-1,
// with the public Sepolia genesis and fork schedule. Values were read from
// the devnet REST API on 2026-12-04. They are committed here so the Gloas
// slot-time tests stay deterministic and offline.
func sepoliaSpectre1Client() *ClientState {
	return &ClientState{
		GenesisTime:    1655733600,
		GenesisSlot:    0,
		SecondsPerSlot: 12,
		SlotsPerEpoch:  32,
		ForkParameters: ForkParameters{
			Gloas: Fork{Epoch: 353024},
		},
	}
}

// spectre1ConsensusStates are the five consensus states stored on spectre-1
// when it was inspected on 2026-12-04. Every state is post-Gloas; the
// timestamp belongs to the parent payload (slot-1 on these particular
// headers), not the finalized beacon slot.
var spectre1ConsensusStates = []struct {
	slot, ts uint64
}{
	{11714368, 1796306004},
	{11714496, 1796307540},
	{11714528, 1796307924},
	{11714560, 1796308308},
	{11722336, 1796401620},
}

// spectre1Updates are the four MsgUpdateClient headers that produced those
// later consensus states: trusted slot, finalized beacon slot, and the
// execution timestamp taken from the proven parent-payload RLP.
var spectre1Updates = []struct {
	trusted, slot, ts uint64
}{
	{11714368, 11714496, 1796307540},
	{11714496, 11714528, 1796307924},
	{11714528, 11714560, 1796308308},
	{11714560, 11722336, 1796401620},
}

func TestGloasSpectre1Timestamps(t *testing.T) {
	cs := sepoliaSpectre1Client()
	require.False(t, cs.executionTimestampMustMatchSlot(spectre1ConsensusStates[0].slot),
		"spectre-1 slots are after the Gloas epoch and must use the relaxed rule")

	var prev uint64
	for i, st := range spectre1ConsensusStates {
		require.NoError(t, validateTimestampSeconds(st.ts), "slot %d", st.slot)
		if i > 0 {
			require.GreaterOrEqual(t, st.ts, prev, "timestamp went backwards at slot %d", st.slot)
		}
		require.NoError(t, cs.validateTimestampAtOrBeforeSlot(st.slot, st.ts), "relaxed rule at slot %d", st.slot)
		// Exact equality against the beacon slot is what stalled PR #400.
		require.ErrorIs(t, cs.validateTimestampAtSlot(st.slot, st.ts), ErrInvalidHeader)
		prev = st.ts
	}

	for _, u := range spectre1Updates {
		var prevTS uint64
		for _, st := range spectre1ConsensusStates {
			if st.slot == u.trusted {
				prevTS = st.ts
				break
			}
		}
		require.NotZero(t, prevTS, "no stored state for trusted slot %d", u.trusted)
		require.NoError(t, cs.validateExecutionTimestamp(prevTS, u.slot, u.ts),
			"live update to slot %d should pass the relaxed rule", u.slot)
	}
}

func TestGloasMissedParentSlotIsAccepted(t *testing.T) {
	// Sepolia Gloas block 11722279 has no block at 11722278. The bid's
	// parent_block_hash is the execution block from slot 11722277
	// (timestamp 1796400924). A naive "slot-1" check would still reject
	// this; the relaxed at-or-before rule accepts it.
	cs := sepoliaSpectre1Client()
	const (
		beaconSlot = 11722279
		parentTS   = 1796400924
		parentSlot = 11722277
	)
	implied, err := cs.impliedSlotAtTimestamp(parentTS)
	require.NoError(t, err)
	require.Equal(t, uint64(parentSlot), implied)

	require.NoError(t, cs.validateTimestampAtOrBeforeSlot(beaconSlot, parentTS))
	require.NoError(t, cs.validateExecutionTimestamp(0, beaconSlot, parentTS))
	require.ErrorIs(t, cs.validateTimestampAtSlot(beaconSlot, parentTS), ErrInvalidHeader)
	require.ErrorIs(t, cs.validateTimestampAtSlot(beaconSlot-1, parentTS), ErrInvalidHeader)
}

func TestGloasRejectsOffGridAndFutureTimestamps(t *testing.T) {
	cs := sepoliaSpectre1Client()
	const (
		beaconSlot = 11722336
		parentTS   = 1796401620 // implied slot 11722335
	)

	t.Run("off-grid timestamp", func(t *testing.T) {
		err := cs.validateTimestampAtOrBeforeSlot(beaconSlot, parentTS+1)
		require.ErrorIs(t, err, ErrInvalidHeader)
		require.Contains(t, err.Error(), "not aligned")
		require.ErrorIs(t, cs.validateExecutionTimestamp(0, beaconSlot, parentTS+1), ErrInvalidHeader)
	})

	t.Run("timestamp after beacon slot", func(t *testing.T) {
		future, err := cs.computeTimestampAtSlot(beaconSlot + 1)
		require.NoError(t, err)
		err = cs.validateTimestampAtOrBeforeSlot(beaconSlot, future)
		require.ErrorIs(t, err, ErrInvalidHeader)
		require.Contains(t, err.Error(), "after finalized slot")
		require.ErrorIs(t, cs.validateExecutionTimestamp(0, beaconSlot, future), ErrInvalidHeader)
	})
}

func TestInitializeAcceptsSpectre1LatestState(t *testing.T) {
	// The relaxed initialize rule must accept spectre-1's current
	// consensus timestamp, which is one slot behind the beacon slot.
	cs := sepoliaSpectre1Client()
	latest := spectre1ConsensusStates[len(spectre1ConsensusStates)-1]
	require.NoError(t, cs.validateTimestampAtOrBeforeSlot(latest.slot, latest.ts))
}
