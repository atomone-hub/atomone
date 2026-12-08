package spectre

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	clienttypes "github.com/cosmos/ibc-go/v10/modules/core/02-client/types"
	channeltypesv2 "github.com/cosmos/ibc-go/v10/modules/core/04-channel/v2/types"
	commitmenttypesv2 "github.com/cosmos/ibc-go/v10/modules/core/23-commitment/types/v2"
	hostv2 "github.com/cosmos/ibc-go/v10/modules/core/24-host/v2"
	"github.com/cosmos/ibc-go/v10/modules/core/exported"

	"cosmossdk.io/log"
	"cosmossdk.io/store"
	"cosmossdk.io/store/metrics"
	storetypes "cosmossdk.io/store/types"
	dbm "github.com/cosmos/cosmos-db"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"

	"github.com/cosmos/cosmos-sdk/runtime"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// setupClientStore sets up a client store for testing.
func setupClientStore(t *testing.T) storetypes.KVStore {
	t.Helper()

	db := dbm.NewMemDB()
	storeKey := storetypes.NewKVStoreKey("spectre-test")
	ms := store.NewCommitMultiStore(db, log.NewNopLogger(), metrics.NewNoOpMetrics())
	ms.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, ms.LoadLatestVersion())

	return ms.GetKVStore(storeKey)
}

// validFixtureClientState returns a client state validated against the
// fixture data.
func validFixtureClientState(t *testing.T) *ClientState {
	t.Helper()
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	initial := rawJSON(fixture.Steps[0].Data)
	cs := decodeClientState(initial["client_state"])
	require.NoError(t, cs.Validate())
	return cs
}

// TestClientStateValidate exercises every validation branch.
func TestClientStateValidate(t *testing.T) {
	tests := []struct {
		name string
		mut  func(cs *ClientState)
	}{
		{"zero chain id", func(cs *ClientState) { cs.ChainId = 0 }},
		{"short genesis validators root", func(cs *ClientState) { cs.GenesisValidatorsRoot = make([]byte, 31) }},
		{"zero seconds per slot", func(cs *ClientState) { cs.SecondsPerSlot = 0 }},
		{"zero slots per epoch", func(cs *ClientState) { cs.SlotsPerEpoch = 0 }},
		{"zero epochs per period", func(cs *ClientState) { cs.EpochsPerSyncCommitteePeriod = 0 }},
		{"zero committee size", func(cs *ClientState) { cs.SyncCommitteeSize = 0 }},
		{"zero min participants", func(cs *ClientState) { cs.MinSyncCommitteeParticipants = 0 }},
		{"min participants above size", func(cs *ClientState) { cs.MinSyncCommitteeParticipants = cs.SyncCommitteeSize + 1 }},
		{"zero latest slot", func(cs *ClientState) { cs.LatestSlot = 0 }},
		{"latest slot before genesis", func(cs *ClientState) { cs.GenesisSlot = cs.LatestSlot + 1 }},
		{"short contract address", func(cs *ClientState) { cs.IbcContractAddress = make([]byte, 19) }},
		{"short commitment slot", func(cs *ClientState) { cs.IbcCommitmentSlot = make([]byte, 31) }},
		{"short fork version", func(cs *ClientState) { cs.ForkParameters.Electra.Version = make([]byte, 3) }},
		{"decreasing fork epochs", func(cs *ClientState) {
			cs.ForkParameters.Capella.Epoch = cs.ForkParameters.Deneb.Epoch + 1
		}},
		{"fulu scheduled before electra", func(cs *ClientState) {
			cs.ForkParameters.Fulu.Epoch = cs.ForkParameters.Electra.Epoch - 1
		}},
		{"gloas scheduled before fulu", func(cs *ClientState) {
			cs.ForkParameters.Gloas.Epoch = 0
		}},
		{"short gloas version", func(cs *ClientState) { cs.ForkParameters.Gloas.Version = make([]byte, 3) }},
		{"missing gloas fork", func(cs *ClientState) { cs.ForkParameters.Gloas = Fork{} }},
		{"latest slot before electra", func(cs *ClientState) {
			cs.ForkParameters.Electra.Epoch = cs.computeEpochAtSlot(cs.LatestSlot) + 1
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cs := validFixtureClientState(t)
			tc.mut(cs)
			require.Error(t, cs.Validate())
		})
	}

	// The unmutated fixture client state validates.
	require.NoError(t, validFixtureClientState(t).Validate())
}

// TestClientStateValidateSimultaneousForks checks that forks scheduled at the
// same epoch are valid. A devnet that starts every fork at genesis, such as the
// Fusaka-from-genesis devnet (fulu_fork_epoch 0 with electra at 0), schedules
// them all at epoch 0, and the client must accept that schedule.
func TestClientStateValidateSimultaneousForks(t *testing.T) {
	cs := validFixtureClientState(t)
	fp := &cs.ForkParameters
	for _, fork := range []*Fork{&fp.Altair, &fp.Bellatrix, &fp.Capella, &fp.Deneb, &fp.Electra, &fp.Fulu} {
		fork.Epoch = 0
	}
	require.NoError(t, cs.Validate(), "every fork up to fulu at genesis")

	fp.Gloas.Epoch = 0
	require.NoError(t, cs.Validate(), "gloas scheduled at the same epoch as fulu")

	fp.Gloas.Epoch = ^uint64(0)
	require.NoError(t, cs.Validate(), "gloas unscheduled")
}

// TestConsensusStateValidateBasic exercises consensus state validation.
func TestConsensusStateValidateBasic(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	consState := decodeConsensusState(rawJSON(fixture.Steps[0].Data)["consensus_state"])
	require.NoError(t, consState.ValidateBasic())

	tests := []struct {
		name string
		mut  func(cs *ConsensusState)
	}{
		{"zero slot", func(cs *ConsensusState) { cs.Slot = 0 }},
		{"short state root", func(cs *ConsensusState) { cs.StateRoot = make([]byte, 31) }},
		{"zero timestamp", func(cs *ConsensusState) { cs.Timestamp = 0 }},
		{"overflowing timestamp", func(cs *ConsensusState) { cs.Timestamp = maxTimestampSeconds + 1 }},
		{"short current committee hash", func(cs *ConsensusState) {
			cs.CurrentSyncCommittee.PubkeysHash = make([]byte, 31)
		}},
		{"short next committee aggregate", func(cs *ConsensusState) {
			cs.NextSyncCommittee.AggregatePubkey = make([]byte, 47)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cs := decodeConsensusState(rawJSON(fixture.Steps[0].Data)["consensus_state"])
			tc.mut(cs)
			require.Error(t, cs.ValidateBasic())
		})
	}
}

// TestHeaderValidateBasic exercises header structural validation.
func TestHeaderValidateBasic(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	msgs := decodeRelayerMessages(t, fixture.Steps[1].Data)
	header := msgs.headers[0].toProto()
	require.NoError(t, header.ValidateBasic())

	tests := []struct {
		name string
		mut  func(h *Header)
	}{
		{"zero trusted slot", func(h *Header) { h.TrustedSlot = 0 }},
		{"missing committee", func(h *Header) { h.ActiveSyncCommittee = nil }},
		{"short committee pubkey", func(h *Header) {
			h.ActiveSyncCommittee.Pubkeys[0] = make([]byte, 47)
		}},
		{"short aggregate", func(h *Header) {
			h.ActiveSyncCommittee.AggregatePubkey = make([]byte, 47)
		}},
		{"zero signature slot", func(h *Header) { h.ConsensusUpdate.SignatureSlot = 0 }},
		{"short signature", func(h *Header) {
			h.ConsensusUpdate.SyncAggregate.SyncCommitteeSignature = make([]byte, 95)
		}},
		{"empty bits", func(h *Header) { h.ConsensusUpdate.SyncAggregate.SyncCommitteeBits = nil }},
		{"oversized finality branch", func(h *Header) {
			h.ConsensusUpdate.FinalityBranch = make([][]byte, 8)
		}},
		{"finality branch node size", func(h *Header) {
			h.ConsensusUpdate.FinalityBranch[0] = make([]byte, 31)
		}},
		{"committee without branch", func(h *Header) {
			h.ConsensusUpdate.NextSyncCommittee = &SyncCommittee{Pubkeys: make([][]byte, 1)}
			h.ConsensusUpdate.NextSyncCommitteeBranch = nil
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := msgs.headers[0].toProto()
			tc.mut(h)
			require.Error(t, h.ValidateBasic())
		})
	}
}

// TestVerifyMembershipEntryPoint drives verifyMembership and
// verifyNonMembership through the client state methods, including their
// error paths.
func TestVerifyMembershipEntryPoint(t *testing.T) {
	cdc := getTestCodec()

	fixture := loadFixture(t, "Test_ICS20TransferERC20TokenfromEthereumToCosmosAndBack")
	runner := newFixtureRunner(t, fixture)

	var recv *channeltypesv2.MsgRecvPacket
	for i := 1; i < len(fixture.Steps); i++ {
		msgs := decodeRelayerMessages(t, fixture.Steps[i].Data)
		if len(msgs.headers) > 0 {
			runner.applyUpdates(msgs)
		}
		if recv == nil && len(msgs.recv) > 0 {
			recv = msgs.recv[0]
		}
	}
	require.NotNil(t, recv)

	// Materialize the tracked consensus states into a client store.
	clientStore := setupClientStore(t)
	cs := runner.clientState
	for slot, cons := range runner.consStates {
		setConsensusState(context.Background(), clientStore, cdc, cons, clienttypes.NewHeight(0, slot))
	}
	setClientState(context.Background(), clientStore, cdc, cs)

	proofBz, err := cdc.Marshal(decodeMembershipProof(recv.ProofCommitment))
	require.NoError(t, err)
	path := commitmenttypesv2.MerklePath{KeyPath: [][]byte{hostv2.PacketCommitmentKey(recv.Packet.SourceClient, recv.Packet.Sequence)}}
	value := channeltypesv2.CommitPacket(recv.Packet)
	ctx := sdk.Context{} // only block time is read; the methods under test do not use it

	// The valid proof verifies through the entry point.
	require.NoError(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, path, value))

	// Frozen clients reject proofs.
	frozen := cs.Clone()
	frozen.Frozen = true
	require.Error(t, frozen.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, path, value))
	require.Error(t, frozen.verifyNonMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, path))

	// Non-zero delay periods are rejected.
	require.Error(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 1, 0, proofBz, path, value))
	require.Error(t, cs.verifyNonMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 1, proofBz, path))

	// Invalid heights are rejected.
	revHeight := clienttypes.NewHeight(1, recv.ProofHeight.GetRevisionHeight())
	require.Error(t, cs.verifyMembership(ctx, clientStore, cdc, revHeight, 0, 0, proofBz, path, value))
	zeroHeight := clienttypes.NewHeight(0, 0)
	require.Error(t, cs.verifyNonMembership(ctx, clientStore, cdc, zeroHeight, 0, 0, proofBz, path))

	// Heights beyond the latest slot are rejected.
	futureHeight := clienttypes.NewHeight(0, cs.LatestSlot+1)
	require.Error(t, cs.verifyMembership(ctx, clientStore, cdc, futureHeight, 0, 0, proofBz, path, value))
	require.Error(t, cs.verifyNonMembership(ctx, clientStore, cdc, futureHeight, 0, 0, proofBz, path))

	// Heights below the pruning window are rejected even when their
	// consensus state is still stored: acceptance must not depend on whether
	// pruning has run.
	stale := cs.Clone()
	stale.LatestSlot = cs.LatestSlot + stale.PruneKeepSlots() + 1
	require.ErrorIs(t, stale.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, path, value), ErrProofHeightBelowWindow)
	require.ErrorIs(t, stale.verifyNonMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, path), ErrProofHeightBelowWindow)
	// The unmodified client still accepts the same proof.
	require.NoError(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, path, value))

	// Missing consensus states are rejected.
	missingHeight := clienttypes.NewHeight(0, recv.ProofHeight.GetRevisionHeight()-1)
	require.Error(t, cs.verifyMembership(ctx, clientStore, cdc, missingHeight, 0, 0, proofBz, path, value))

	// Garbage proofs are rejected.
	require.Error(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, []byte("garbage"), path, value))

	// Wrong-length proof fields are rejected instead of zero-substituted.
	mutate := func(f func(*MembershipProof)) []byte {
		p := decodeMembershipProof(recv.ProofCommitment)
		f(p)
		bz, err := cdc.Marshal(p)
		require.NoError(t, err)
		return bz
	}
	badKey := mutate(func(p *MembershipProof) { p.StorageProof.Key = p.StorageProof.Key[:31] })
	require.ErrorIs(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, badKey, path, value), ErrInvalidProof)
	badStorageRoot := mutate(func(p *MembershipProof) {
		p.AccountProof.StorageRoot = append(append([]byte(nil), p.AccountProof.StorageRoot...), 0x00)
	})
	require.ErrorIs(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, badStorageRoot, path, value), ErrInvalidProof)
	badValue := mutate(func(p *MembershipProof) { p.StorageProof.Value = p.StorageProof.Value[:31] })
	require.ErrorIs(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, badValue, path, value), ErrInvalidProof)
	require.ErrorIs(t, cs.verifyNonMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, badValue, path), ErrInvalidProof)
	// A wrong-length expected value is rejected too.
	require.ErrorIs(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, path, value[:31]), ErrInvalidProof)

	// Wrong path types are rejected.
	require.Error(t, cs.verifyMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, nil, value))
	require.Error(t, cs.verifyNonMembership(ctx, clientStore, cdc, recv.ProofHeight, 0, 0, proofBz, nil))
}

// TestValidateUpdateBounds verifies the size bounds on variable-length
// execution payload fields, including the fixed-size logs bloom.
func TestValidateUpdateBounds(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	headerRaw := fixtureHeaderRaw(t, fixture, 1)

	mkUpdate := func(mut func(u *LightClientUpdate)) *LightClientUpdate {
		h := decodeHeader(headerRaw).toProto()
		mut(&h.ConsensusUpdate)
		return &h.ConsensusUpdate
	}

	require.NoError(t, validateUpdateBounds(mkUpdate(func(u *LightClientUpdate) {})))

	tests := []struct {
		name string
		mut  func(u *LightClientUpdate)
	}{
		{"short attested logs_bloom", func(u *LightClientUpdate) {
			u.AttestedHeader.Execution.LogsBloom = u.AttestedHeader.Execution.LogsBloom[:255]
		}},
		{"long finalized logs_bloom", func(u *LightClientUpdate) {
			u.FinalizedHeader.Execution.LogsBloom = append(append([]byte(nil), u.FinalizedHeader.Execution.LogsBloom...), 0)
		}},
		{"oversized attested logs_bloom", func(u *LightClientUpdate) {
			u.AttestedHeader.Execution.LogsBloom = make([]byte, 1<<20)
		}},
		{"oversized finalized logs_bloom", func(u *LightClientUpdate) {
			u.FinalizedHeader.Execution.LogsBloom = make([]byte, 1<<20)
		}},
		{"oversized attested extra_data", func(u *LightClientUpdate) {
			u.AttestedHeader.Execution.ExtraData = make([]byte, 33)
		}},
		{"oversized finalized extra_data", func(u *LightClientUpdate) {
			u.FinalizedHeader.Execution.ExtraData = make([]byte, 33)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, validateUpdateBounds(mkUpdate(tc.mut)))
		})
	}
}

// bitsWithParticipants returns a sync committee bitfield of the given size
// (in members) with the first n bits set.
func bitsWithParticipants(t *testing.T, size uint64, n int) []byte {
	t.Helper()
	bits := make([]byte, (size+7)/8)
	for i := range n {
		bits[i/8] |= 1 << uint(i%8)
	}
	return bits
}

// TestSupermajorityRequired verifies that updates clearing the configured
// minimum participant count but not the two-thirds supermajority are
// rejected, both as headers and as misbehaviour updates: two conflicting
// updates signed by disjoint small subsets must not freeze the client.
func TestSupermajorityRequired(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	runner := newFixtureRunner(t, fixture)
	msgs := decodeRelayerMessages(t, fixture.Steps[1].Data)
	header := msgs.headers[0]
	trusted := runner.consStates[header.TrustedSlot]
	currentTime := header.ConsensusUpdate.AttestedHeader.Execution.Timestamp + 1000
	currentSlot, err := runner.clientState.computeSlotAtTimestamp(currentTime)
	require.NoError(t, err)

	// The fixture committee has 32 members with a minimum of 11 participants;
	// 20 participants clear the minimum but not the 2/3 supermajority (22).
	size := runner.clientState.SyncCommitteeSize
	nParticipants := int(size*2/3) - 1
	belowSupermajority := bitsWithParticipants(t, size, nParticipants)
	require.Greater(t, uint64(nParticipants), runner.clientState.MinSyncCommitteeParticipants,
		"test bitfield must clear the configured participant minimum")

	headerRaw := fixtureHeaderRaw(t, fixture, 1)

	t.Run("update requires a supermajority", func(t *testing.T) {
		h := decodeHeader(headerRaw).toProto()
		h.ConsensusUpdate.SyncAggregate.SyncCommitteeBits = belowSupermajority
		err := runner.clientState.validateLightClientUpdate(
			trusted, h.ActiveSyncCommittee, &h.ConsensusUpdate, currentSlot, h.IsNextCommittee,
		)
		require.ErrorIs(t, err, ErrNotEnoughSignatures)
	})

	t.Run("misbehaviour updates require a supermajority", func(t *testing.T) {
		// Decode two independent copies: proto assignments share nested slices,
		// so mutating Update_2 would also mutate Update_1.
		h1 := decodeHeader(headerRaw).toProto()
		h2 := decodeHeader(headerRaw).toProto()
		mis := &Misbehaviour{
			TrustedSlot:         h1.TrustedSlot,
			ActiveSyncCommittee: h1.ActiveSyncCommittee,
			IsNextCommittee:     h1.IsNextCommittee,
			Update_1:            h1.ConsensusUpdate,
			Update_2:            h2.ConsensusUpdate,
		}
		// Conflicting finalized headers so the pair qualifies as a candidate
		// conflict; the supermajority check must still reject both updates.
		mis.Update_2.FinalizedHeader.Beacon.BodyRoot[0] ^= 0xff
		mis.Update_1.SyncAggregate.SyncCommitteeBits = belowSupermajority
		mis.Update_2.SyncAggregate.SyncCommitteeBits = belowSupermajority

		err := runner.clientState.verifyMisbehaviour(trusted, currentTime, mis)
		require.ErrorIs(t, err, ErrNotEnoughSignatures)
	})
}

// TestVerifyMisbehaviourPaths exercises the misbehaviour verification error
// paths; real conflicting updates do not exist in the fixtures.
func TestVerifyMisbehaviourPaths(t *testing.T) {
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	runner := newFixtureRunner(t, fixture)
	msgs := decodeRelayerMessages(t, fixture.Steps[1].Data)
	header := msgs.headers[0]
	trusted := runner.consStates[header.TrustedSlot]
	currentTime := header.ConsensusUpdate.AttestedHeader.Execution.Timestamp + 1000

	mkMis := func(mut func(mis *Misbehaviour)) *Misbehaviour {
		other := cloneHeader(t, header.toProto())
		mis := &Misbehaviour{
			TrustedSlot:         header.TrustedSlot,
			ActiveSyncCommittee: header.ActiveSyncCommittee,
			IsNextCommittee:     header.IsNextCommittee,
			Update_1:            header.ConsensusUpdate,
			Update_2:            other.ConsensusUpdate,
		}
		mut(mis)
		return mis
	}

	// Identical finalized headers are not a conflict.
	require.Error(t, runner.clientState.verifyMisbehaviour(trusted, currentTime, mkMis(func(m *Misbehaviour) {})),
		"identical updates are not a conflict")

	// Finalized slots must match.
	require.Error(t, runner.clientState.verifyMisbehaviour(trusted, currentTime, mkMis(func(m *Misbehaviour) {
		m.Update_2.FinalizedHeader.Beacon.Slot = m.Update_1.FinalizedHeader.Beacon.Slot + 1
	})))

	// A tampered second update fails verification.
	require.Error(t, runner.clientState.verifyMisbehaviour(trusted, currentTime, mkMis(func(m *Misbehaviour) {
		m.Update_2.FinalizedHeader.Beacon.BodyRoot[0] ^= 0xff
	})))

	// A tampered committee fails the trusted committee check.
	require.Error(t, runner.clientState.verifyMisbehaviour(trusted, currentTime, mkMis(func(m *Misbehaviour) {
		m.ActiveSyncCommittee.AggregatePubkey[0] ^= 0xff
	})))

	// Structurally invalid misbehaviour is rejected by ValidateBasic.
	require.Error(t, mkMis(func(m *Misbehaviour) { m.TrustedSlot = 0 }).ValidateBasic())
	require.Equal(t, ModuleName, mkMis(func(m *Misbehaviour) {}).ClientType())
}

// TestMisbehaviourFreezeAndStatus verifies freezing through the module
// interface.
func TestMisbehaviourFreezeAndStatus(t *testing.T) {
	cdc := getTestCodec()
	fixture := loadFixture(t, "Test_TimeoutPacketFromCosmos")
	initial := rawJSON(fixture.Steps[0].Data)
	cs := decodeClientState(initial["client_state"])
	consState := decodeConsensusState(initial["consensus_state"])

	db := dbm.NewMemDB()
	storeKey := storetypes.NewKVStoreKey("spectre-test")
	ms := store.NewCommitMultiStore(db, log.NewNopLogger(), metrics.NewNoOpMetrics())
	ms.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, ms.LoadLatestVersion())
	ctx := sdk.NewContext(ms, cmtproto.Header{Time: time.Unix(1, 0)}, false, log.NewNopLogger())

	module := NewLightClientModule(cdc, clienttypes.NewStoreProvider(runtime.NewKVStoreService(storeKey)))
	const clientID = "spectre-0"

	clientStateBz, err := cs.Marshal()
	require.NoError(t, err)
	consensusStateBz, err := consState.Marshal()
	require.NoError(t, err)
	require.NoError(t, module.Initialize(ctx, clientID, clientStateBz, consensusStateBz))

	// Freezing through misbehaviour handling flips the status to frozen.
	msgs := decodeRelayerMessages(t, fixture.Steps[1].Data)
	header := msgs.headers[0].toProto()
	module.UpdateStateOnMisbehaviour(ctx, clientID, header)
	require.Equal(t, exported.Frozen, module.Status(ctx, clientID))

	// Frozen clients reject updates at verification.
	updateCtx := sdk.NewContext(ms, cmtproto.Header{
		Time: time.Unix(int64(header.ConsensusUpdate.AttestedHeader.Execution.Timestamp+1000), 0),
	}, false, log.NewNopLogger())
	require.Error(t, module.VerifyClientMessage(updateCtx, clientID, header))

	// Misbehaviour reports on a frozen client report no misbehaviour.
	require.False(t, module.CheckForMisbehaviour(updateCtx, clientID, header))

	// Unknown clients report unknown status.
	require.Equal(t, exported.Unknown, module.Status(ctx, "spectre-999"))

	// Recovery and upgrades are unsupported.
	require.Error(t, module.RecoverClient(ctx, clientID, clientID))
	require.Error(t, module.VerifyUpgradeAndUpdateState(ctx, clientID, nil, nil, nil, nil))
}
