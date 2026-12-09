package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	tmproto "github.com/cometbft/cometbft/proto/tendermint/types"

	"cosmossdk.io/collections"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/gov"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"

	atomoneapp "github.com/atomone-hub/atomone/app"
	"github.com/atomone-hub/atomone/app/helpers"
	coredaoskeeper "github.com/atomone-hub/atomone/x/coredaos/keeper"
	"github.com/atomone-hub/atomone/x/coredaos/types"
)

// nextQuorumCheck returns the time of the pending quorum check of a proposal.
func nextQuorumCheck(t *testing.T, app *atomoneapp.AtomOneApp, ctx sdk.Context, proposalID uint64) (time.Time, govv1.QuorumCheckQueueEntry, bool) {
	t.Helper()
	var (
		at    time.Time
		entry govv1.QuorumCheckQueueEntry
		found bool
	)
	err := app.GovKeeper.QuorumCheckQueue.Walk(ctx, nil, func(k collections.Pair[time.Time, uint64], v govv1.QuorumCheckQueueEntry) (bool, error) {
		if k.K2() == proposalID {
			at, entry, found = k.K1(), v, true
			return true, nil
		}
		return false, nil
	})
	require.NoError(t, err)
	return at, entry, found
}

// TestExtendVotingPeriodKeepsQuorumChecksToTheEnd checks that after a Core DAO
// extends a proposal past its quorum timeout, ADR-001 quorum checks keep
// running until the extended voting end time, and that a quorum crossed just
// before that end still extends the voting period.
func TestExtendVotingPeriodKeepsQuorumChecksToTheEnd(t *testing.T) {
	tests := []struct {
		name             string
		quorumCheckCount uint64
		// checksBefore is the number of quorum checks run before the extension;
		// quorumCheckCount means only the check at the original end time is left.
		checksBefore int
		extensions   int
		voteAtEnd    bool
	}{
		{name: "after the first check", quorumCheckCount: 7, checksBefore: 1, extensions: 1},
		{name: "with only the last check left", quorumCheckCount: 7, checksBefore: 7, extensions: 1},
		{name: "single quorum check", quorumCheckCount: 1, checksBefore: 1, extensions: 1},
		{name: "three consecutive extensions", quorumCheckCount: 7, checksBefore: 3, extensions: 3},
		{name: "quorum crossed before the extended end", quorumCheckCount: 7, checksBefore: 7, extensions: 1, voteAtEnd: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := helpers.Setup(t)
			ctx := app.NewUncachedContext(false, tmproto.Header{Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
			ms := coredaoskeeper.NewMsgServer(app.CoreDaosKeeper)

			steeringDAO := sdk.AccAddress([]byte("steering_dao________")).String()
			params := types.DefaultParams()
			params.SteeringDaoAddress = steeringDAO
			require.NoError(t, app.CoreDaosKeeper.Params.Set(ctx, params))

			govParams, err := app.GovKeeper.Params.Get(ctx)
			require.NoError(t, err)
			govParams.QuorumCheckCount = tt.quorumCheckCount
			require.NoError(t, app.GovKeeper.Params.Set(ctx, govParams))

			proposal := submitBankSendProposalReal(t, app, ctx, true)

			// run the first quorum checks with no votes
			for range tt.checksBefore {
				at, _, found := nextQuorumCheck(t, app, ctx, proposal.Id)
				require.True(t, found)
				ctx = ctx.WithBlockTime(at)
				require.NoError(t, gov.EndBlocker(ctx, app.GovKeeper))
			}
			_, entry, found := nextQuorumCheck(t, app, ctx, proposal.Id)
			require.True(t, found)
			require.Positive(t, entry.QuorumChecksDone)

			ctx = ctx.WithBlockTime(ctx.BlockTime().Add(time.Second))
			for range tt.extensions {
				_, err := ms.ExtendVotingPeriod(ctx, &types.MsgExtendVotingPeriod{Extender: steeringDAO, ProposalId: proposal.Id})
				require.NoError(t, err)
			}
			proposal, err = app.GovKeeper.Proposals.Get(ctx, proposal.Id)
			require.NoError(t, err)
			extendedEnd := *proposal.VotingEndTime

			// run the remaining checks; the last one must fall on the extended end
			var lastCheck time.Time
			for {
				at, _, found := nextQuorumCheck(t, app, ctx, proposal.Id)
				if !found {
					break
				}
				require.False(t, at.After(extendedEnd))
				// the gov EndBlocker truncates the interval between checks to whole
				// nanoseconds, so the last check can fall a few nanoseconds early
				isLast := extendedEnd.Sub(at) < time.Millisecond
				if tt.voteAtEnd && isLast {
					voter := firstDelegator(t, app, ctx)
					require.NoError(t, app.GovKeeper.AddVote(ctx, proposal.Id, voter, govv1.NewNonSplitVoteOption(govv1.OptionYes), ""))
				}
				ctx = ctx.WithBlockTime(at)
				require.NoError(t, gov.EndBlocker(ctx, app.GovKeeper))
				lastCheck = at
			}
			require.WithinDuration(t, extendedEnd, lastCheck, time.Millisecond)

			if tt.voteAtEnd {
				proposal, err = app.GovKeeper.Proposals.Get(ctx, proposal.Id)
				require.NoError(t, err)
				require.Equal(t, govv1.StatusVotingPeriod, proposal.Status)
				require.Equal(t, lastCheck.Add(*govParams.MaxVotingPeriodExtension), *proposal.VotingEndTime)
			}
		})
	}
}

// firstDelegator returns the delegator of the genesis validator.
func firstDelegator(t *testing.T, app *atomoneapp.AtomOneApp, ctx sdk.Context) sdk.AccAddress {
	t.Helper()
	delegations, err := app.StakingKeeper.GetAllDelegations(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, delegations)
	addr, err := sdk.AccAddressFromBech32(delegations[0].DelegatorAddress)
	require.NoError(t, err)
	return addr
}
