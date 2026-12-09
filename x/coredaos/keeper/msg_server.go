package keeper

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/errors"
	"cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkgovtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"

	"github.com/atomone-hub/atomone/x/coredaos/types"
)

var _ types.MsgServer = (*MsgServer)(nil)

type MsgServer struct {
	k *Keeper
}

// NewMsgServer returns the MsgServer implementation.
func NewMsgServer(k *Keeper) types.MsgServer {
	return &MsgServer{k: k}
}

// UpdateParams defines a method that updates the module's parameters. The signer of the message must
// be the module authority.
func (ms MsgServer) UpdateParams(goCtx context.Context, msg *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)

	if ms.k.GetAuthority() != msg.Authority {
		return nil, types.ErrInvalidSigner.Wrapf("invalid authority; expected %s, got %s", ms.k.GetAuthority(), msg.Authority)
	}

	params := msg.Params
	// check if any of the core DAOs has bonded or unbonding tokens, and if so return an error
	if params.SteeringDaoAddress != "" {
		steeringDaoAddr := sdk.MustAccAddressFromBech32(params.SteeringDaoAddress)
		delegatorBonded, err := ms.k.stakingKeeper.GetDelegatorBonded(ctx, steeringDaoAddr)
		if err != nil {
			return nil, err
		}
		delegatorUnbonded, err := ms.k.stakingKeeper.GetDelegatorUnbonding(ctx, steeringDaoAddr)
		if err != nil {
			return nil, err
		}
		if delegatorBonded.GT(math.ZeroInt()) ||
			delegatorUnbonded.GT(math.ZeroInt()) {
			return nil, types.ErrCannotStake.Wrapf("cannot update params while Steering DAO has bonded or unbonding tokens")
		}

		// normalize address
		params.SteeringDaoAddress = steeringDaoAddr.String()
	}
	if params.OversightDaoAddress != "" {
		oversightDaoAddr := sdk.MustAccAddressFromBech32(params.OversightDaoAddress)

		delegatorBonded, err := ms.k.stakingKeeper.GetDelegatorBonded(ctx, oversightDaoAddr)
		if err != nil {
			return nil, err
		}
		delegatorUnbonded, err := ms.k.stakingKeeper.GetDelegatorUnbonding(ctx, oversightDaoAddr)
		if err != nil {
			return nil, err
		}
		if delegatorBonded.GT(math.ZeroInt()) ||
			delegatorUnbonded.GT(math.ZeroInt()) {
			return nil, types.ErrCannotStake.Wrapf("cannot update params while Oversight DAO has bonded or unbonding tokens")
		}

		// normalize address
		params.OversightDaoAddress = oversightDaoAddr.String()
	}
	if err := ms.k.Params.Set(ctx, params); err != nil {
		return nil, errors.Wrapf(err, "error setting params")
	}

	return &types.MsgUpdateParamsResponse{}, nil
}

// AnnotateProposal adds an annotation to the proposal with the given ID.
// The annotation is a string that can be used to provide additional context or information about the proposal.
// The proposal must be in the voting period for the annotation to be added.
// It is only available to the Steering DAO.
func (ms MsgServer) AnnotateProposal(goCtx context.Context, msg *types.MsgAnnotateProposal) (*types.MsgAnnotateProposalResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	params := ms.k.GetParams(ctx)

	logger := ms.k.Logger(ctx)

	if params.SteeringDaoAddress == "" {
		logger.Info("Steering DAO address is not set, function is disabled")

		return nil, types.ErrFunctionDisabled.Wrapf("Steering DAO address is not set")
	}

	if !sdk.MustAccAddressFromBech32(msg.Annotator).Equals(sdk.MustAccAddressFromBech32(params.SteeringDaoAddress)) {
		logger.Error(
			"invalid authority for annotating proposal",
			"expected", params.SteeringDaoAddress,
			"got", msg.Annotator,
		)

		return nil, types.ErrInvalidSigner.Wrapf("invalid authority; expected %s, got %s", params.SteeringDaoAddress, msg.Annotator)
	}

	proposal, err := ms.k.govKeeper.Proposals.Get(ctx, msg.ProposalId)
	if err != nil {
		logger.Error(
			"proposal not found",
			"proposal_id", msg.ProposalId,
			"authority", msg.Annotator,
		)

		return nil, types.ErrUnknownProposal.Wrapf("proposal with ID %d not found", msg.ProposalId)
	}
	if proposal.Status != govv1.StatusVotingPeriod {
		logger.Error(
			"proposal is not in voting period",
			"proposal", proposal.Id,
			"status", proposal.Status,
			"authority", msg.Annotator,
		)

		return nil, sdkgovtypes.ErrInactiveProposal.Wrapf("proposal with ID %d is not in voting period", msg.ProposalId)
	}

	// Check if the proposal already has an annotation, if so, allow overwriting only if the `overwrite` flag is set to true.
	if proposal.Annotation != "" && !msg.Overwrite {
		logger.Error(
			"proposal already has an annotation and overwrite is set to false",
			"proposal", proposal.Id,
			"authority", msg.Annotator,
		)

		return nil, types.ErrAnnotationAlreadyPresent.Wrapf("proposal with ID %d already has an annotation", msg.ProposalId)
	}

	proposal.Annotation = msg.Annotation
	if err := ms.k.govKeeper.SetProposal(ctx, proposal); err != nil {
		return nil, errors.Wrapf(err, "error setting proposal")
	}

	logger.Info(
		"proposal annotated",
		"proposal", proposal.Id,
		"authority", msg.Annotator,
	)

	// Emit event for proposal annotation
	ctx.EventManager().EmitEvents(sdk.Events{
		sdk.NewEvent(
			types.EventTypeAnnotateProposal,
			sdk.NewAttribute(types.AttributeKeyProposalID, fmt.Sprintf("%d", proposal.Id)),
			sdk.NewAttribute(types.AttributeKeySigner, msg.Annotator),
		),
	})

	return &types.MsgAnnotateProposalResponse{}, nil
}

// EndorseProposal allows the Steering DAO to endorse a proposal.
// It requires the proposal to be in the voting period, and the endorsing account must be the Steering DAO.
// A proposal can only be endorsed once.
func (ms MsgServer) EndorseProposal(goCtx context.Context, msg *types.MsgEndorseProposal) (*types.MsgEndorseProposalResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	params := ms.k.GetParams(ctx)

	logger := ms.k.Logger(ctx)

	if params.SteeringDaoAddress == "" {
		logger.Info("Steering DAO address is not set, function is disabled")

		return nil, types.ErrFunctionDisabled.Wrapf("Steering DAO address is not set")
	}

	if !sdk.MustAccAddressFromBech32(msg.Endorser).Equals(sdk.MustAccAddressFromBech32(params.SteeringDaoAddress)) {
		logger.Error(
			"invalid authority for endorsing proposal",
			"expected", params.SteeringDaoAddress,
			"got", msg.Endorser,
		)

		return nil, types.ErrInvalidSigner.Wrapf("invalid authority; expected %s, got %s", params.SteeringDaoAddress, msg.Endorser)
	}

	proposal, err := ms.k.govKeeper.Proposals.Get(ctx, msg.ProposalId)
	if err != nil {
		logger.Error(
			"proposal not found",
			"proposal_id", msg.ProposalId,
			"authority", msg.Endorser,
		)

		return nil, types.ErrUnknownProposal.Wrapf("proposal with ID %d not found", msg.ProposalId)
	}
	if proposal.Status != govv1.StatusVotingPeriod {
		logger.Error(
			"proposal is not in voting period",
			"proposal", proposal.Id,
			"status", proposal.Status,
			"authority", msg.Endorser,
		)

		return nil, sdkgovtypes.ErrInactiveProposal.Wrapf("proposal with ID %d is not in voting period", msg.ProposalId)
	}
	if proposal.Endorsed {
		logger.Error(
			"proposal has already been endorsed",
			"proposal", proposal.Id,
			"authority", msg.Endorser,
		)

		return nil, types.ErrProposalAlreadyEndorsed.Wrapf("proposal with ID %d has already been endorsed", msg.ProposalId)
	}

	proposal.Endorsed = true
	if err := ms.k.govKeeper.SetProposal(ctx, proposal); err != nil {
		return nil, errors.Wrapf(err, "error setting proposal")
	}

	logger.Info(
		"proposal endorsed",
		"proposal", proposal.Id,
		"authority", msg.Endorser,
	)

	// Emit event for proposal endorsement
	ctx.EventManager().EmitEvents(sdk.Events{
		sdk.NewEvent(
			types.EventTypeEndorseProposal,
			sdk.NewAttribute(types.AttributeKeyProposalID, fmt.Sprintf("%d", proposal.Id)),
			sdk.NewAttribute(types.AttributeKeySigner, msg.Endorser),
		),
	})

	return &types.MsgEndorseProposalResponse{}, nil
}

// ExtendVotingPeriod allows the signer to extend the voting period of a proposal.
// The proposal must be in the voting period, and the signer must be the designated
// Steering DAO or Oversight DAO.
// The voting period cannot be extended further than the maximum defined in the module parameters.
// The extension duration is defined in the module parameters.
func (ms MsgServer) ExtendVotingPeriod(goCtx context.Context, msg *types.MsgExtendVotingPeriod) (*types.MsgExtendVotingPeriodResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	params := ms.k.GetParams(ctx)

	logger := ms.k.Logger(ctx)

	if params.SteeringDaoAddress == "" && params.OversightDaoAddress == "" {
		logger.Info("Steering DAO address and Oversight DAO address are not set, function is disabled")

		return nil, types.ErrFunctionDisabled.Wrapf("Steering DAO address and Oversight DAO address are not set")
	}

	extenderAddr := sdk.MustAccAddressFromBech32(msg.Extender)
	isSteeringDao := params.SteeringDaoAddress != "" && extenderAddr.Equals(sdk.MustAccAddressFromBech32(params.SteeringDaoAddress))
	isOversightDao := params.OversightDaoAddress != "" && extenderAddr.Equals(sdk.MustAccAddressFromBech32(params.OversightDaoAddress))
	if !isSteeringDao && !isOversightDao {
		// one of the two addresses must be set otherwise it would have been caught earlier
		addressesString := fmt.Sprintf("%s or %s", params.SteeringDaoAddress, params.OversightDaoAddress)
		if params.SteeringDaoAddress == "" {
			addressesString = params.OversightDaoAddress
		} else if params.OversightDaoAddress == "" {
			addressesString = params.SteeringDaoAddress
		}

		logger.Error(
			"invalid authority for extending voting period",
			"expected", addressesString,
			"got", msg.Extender,
		)

		return nil, types.ErrInvalidSigner.Wrapf("invalid authority; expected %s, got %s", addressesString, msg.Extender)
	}

	proposal, err := ms.k.govKeeper.Proposals.Get(ctx, msg.ProposalId)
	if err != nil {
		logger.Error(
			"proposal not found",
			"proposal_id", msg.ProposalId,
			"authority", msg.Extender,
		)

		return nil, types.ErrUnknownProposal.Wrapf("proposal with ID %d not found", msg.ProposalId)
	}
	if proposal.Status != govv1.StatusVotingPeriod {
		logger.Error(
			"proposal is not in voting period",
			"proposal", proposal.Id,
			"status", proposal.Status,
			"authority", msg.Extender,
		)

		return nil, sdkgovtypes.ErrInactiveProposal.Wrapf("proposal with ID %d is not in voting period", msg.ProposalId)
	}
	if proposal.TimesVotingPeriodExtended >= params.VotingPeriodExtensionsLimit {
		logger.Error(
			"proposal has reached the maximum number of voting period extensions",
			"proposal", proposal.Id,
			"times_extended", proposal.TimesVotingPeriodExtended,
			"authority", msg.Extender,
		)

		return nil, sdkgovtypes.ErrInvalidProposalContent.Wrapf("proposal with ID %d has reached the maximum number of voting period extensions", msg.ProposalId)
	}

	newEndTime := proposal.VotingEndTime.Add(*params.VotingPeriodExtensionDuration)

	// Update ActiveProposalsQueue with new VotingEndTime
	if err := ms.k.govKeeper.ActiveProposalsQueue.Remove(ctx, collections.Join(*proposal.VotingEndTime, proposal.Id)); err != nil {
		return nil, errors.Wrapf(err, "error removing proposal from active proposal queue")
	}
	proposal.VotingEndTime = &newEndTime
	if err := ms.k.govKeeper.ActiveProposalsQueue.Set(ctx, collections.Join(*proposal.VotingEndTime, proposal.Id), proposal.Id); err != nil {
		return nil, errors.Wrapf(err, "error inserting proposal into active proposal queue")
	}

	proposal.TimesVotingPeriodExtended++
	if err := ms.k.govKeeper.SetProposal(ctx, proposal); err != nil {
		return nil, errors.Wrapf(err, "error setting proposal")
	}

	if err := ms.respaceQuorumChecks(ctx, proposal.Id, newEndTime); err != nil {
		return nil, errors.Wrapf(err, "error rescheduling quorum checks")
	}

	logger.Info(
		"voting period extended",
		"proposal", proposal.Id,
		"new_end_time", proposal.VotingEndTime,
		"authority", msg.Extender,
		"times_extended", proposal.TimesVotingPeriodExtended,
	)

	// Emit event for voting period extension
	ctx.EventManager().EmitEvents(sdk.Events{
		sdk.NewEvent(
			types.EventTypeExtendVotingPeriod,
			sdk.NewAttribute(types.AttributeKeyProposalID, fmt.Sprintf("%d", proposal.Id)),
			sdk.NewAttribute(types.AttributeKeySigner, msg.Extender),
			sdk.NewAttribute(types.AttributeKeyNewEndTime, proposal.VotingEndTime.String()),
			sdk.NewAttribute(types.AttributeKeyTimesExtended, fmt.Sprintf("%d", proposal.TimesVotingPeriodExtended)),
		),
	})

	return &types.MsgExtendVotingPeriodResponse{}, nil
}

// respaceQuorumChecks spreads the pending ADR-001 quorum checks of a proposal
// whose voting period was extended over the time left until the new end time,
// so that the last check still happens at the end of voting.
//
// The gov EndBlocker spaces the checks over the current voting end time but
// stops after QuorumCheckCount of them. Once the quorum timeout has passed
// (QuorumChecksDone > 0), the remaining checks would end before an extended
// end time; the entry is then replaced by one that runs QuorumCheckCount checks
// between now and the new end time. Before the timeout the entry is left as
// is, since its checks are spaced over the extended end time already. Without
// an entry (quorum checks disabled, or quorum already reached) there is
// nothing to do.
func (ms MsgServer) respaceQuorumChecks(ctx sdk.Context, proposalID uint64, newEndTime time.Time) error {
	var (
		key   collections.Pair[time.Time, uint64]
		entry govv1.QuorumCheckQueueEntry
		found bool
	)
	err := ms.k.govKeeper.QuorumCheckQueue.Walk(ctx, nil, func(k collections.Pair[time.Time, uint64], v govv1.QuorumCheckQueueEntry) (bool, error) {
		if k.K2() == proposalID {
			key, entry, found = k, v, true
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	if !found || entry.QuorumChecksDone == 0 || entry.QuorumCheckCount == 0 {
		return nil
	}

	now := ctx.BlockTime()
	interval := newEndTime.Sub(now) / time.Duration(entry.QuorumCheckCount)
	nextCheck := now.Add(interval)
	if interval <= 0 || nextCheck.After(newEndTime) {
		nextCheck = newEndTime
	}

	// The gov EndBlocker derives the interval between checks from
	// QuorumTimeoutTime and counts the checks done, so with these values it
	// runs the checks at now + i*interval, the last one at newEndTime.
	entry.QuorumTimeoutTime = &now
	entry.QuorumChecksDone = 1

	if err := ms.k.govKeeper.QuorumCheckQueue.Remove(ctx, key); err != nil {
		return err
	}
	return ms.k.govKeeper.QuorumCheckQueue.Set(ctx, collections.Join(nextCheck, proposalID), entry)
}

// VetoProposal allows the signer to veto a proposal.
// The proposal must be in the voting period, and the signer must be the designated Oversight DAO.
// If the proposal is vetoed, it will be removed from the active proposals queue and rejected.
func (ms MsgServer) VetoProposal(goCtx context.Context, msg *types.MsgVetoProposal) (*types.MsgVetoProposalResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	params := ms.k.GetParams(ctx)

	logger := ms.k.Logger(ctx)

	if params.OversightDaoAddress == "" {
		logger.Info("Oversight DAO address is not set, function is disabled")

		return nil, types.ErrFunctionDisabled.Wrapf("Oversight DAO address is not set")
	}

	if !sdk.MustAccAddressFromBech32(msg.Vetoer).Equals(sdk.MustAccAddressFromBech32(params.OversightDaoAddress)) {
		logger.Error(
			"invalid authority for vetoing proposal",
			"expected", params.OversightDaoAddress,
			"got", msg.Vetoer,
		)

		return nil, types.ErrInvalidSigner.Wrapf("invalid authority; expected %s, got %s", params.OversightDaoAddress, msg.Vetoer)
	}

	proposal, err := ms.k.govKeeper.Proposals.Get(ctx, msg.ProposalId)
	if err != nil {
		logger.Error(
			"proposal not found",
			"proposal_id", msg.ProposalId,
			"authority", msg.Vetoer,
		)

		return nil, types.ErrUnknownProposal.Wrapf("proposal with ID %d not found", msg.ProposalId)
	}
	if proposal.Status != govv1.StatusVotingPeriod {
		logger.Error(
			"proposal is not in voting period",
			"proposal", proposal.Id,
			"status", proposal.Status,
			"authority", msg.Vetoer,
		)

		return nil, sdkgovtypes.ErrInactiveProposal.Wrapf("proposal with ID %d is not in voting period", msg.ProposalId)
	}

	// Check if the proposal contains a change of the oversight DAO address.
	// If so, vetoing the proposal would create a scenario where the current oversight DAO can prevent its own replacement.
	// Self-executing authz.MsgExec wrappers are rejected at submission, so only top-level messages need inspection.
	for _, anyMsg := range proposal.Messages {
		var flatMsg sdk.Msg
		if err := ms.k.cdc.UnpackAny(anyMsg, &flatMsg); err != nil {
			continue
		}
		updateParamsMsg, ok := flatMsg.(*types.MsgUpdateParams)
		if !ok {
			continue
		}
		proposedOversightAddr, err := sdk.AccAddressFromBech32(updateParamsMsg.Params.OversightDaoAddress)
		// treat parse error as a change of address, not using MustAccAddressFromBech32 because address could be empty
		if err != nil || !proposedOversightAddr.Equals(sdk.MustAccAddressFromBech32(params.OversightDaoAddress)) {
			logger.Error(
				"proposal contains a change of the oversight DAO address, vetoing it would prevent the replacement of the current oversight DAO",
				"proposal", proposal.Id,
				"current_oversight_dao_address", params.OversightDaoAddress,
				"new_oversight_dao_address", updateParamsMsg.Params.OversightDaoAddress,
			)
			return nil, types.ErrInvalidVeto.Wrapf("proposal with ID %d contains a change of the oversight DAO address, vetoing it would prevent the replacement of the current oversight DAO", proposal.Id)
		}
	}

	// Mark the proposal as vetoed. This is O(1) and cannot be priced out of a
	// block. The potentially unbounded cleanup (refunding/burning every deposit
	// and deleting every vote) is deferred to the module EndBlocker, which runs
	// under the infinite block gas meter, exactly as x/gov cleans up rejected
	// proposals. Doing that work here — under the metered transaction gas meter,
	// itself capped by block.max_gas — would let anyone make a proposal
	// unvetoable simply by inflating its deposit or vote count.
	proposal.Status = govv1.StatusVetoed

	// Since the proposal is vetoed, we set the final tally result to an empty tally
	// and the voting period ends immediately
	emptyTally := govv1.EmptyTallyResult()
	proposal.FinalTallyResult = &emptyTally
	origEndTime := proposal.VotingEndTime
	blockTime := ctx.BlockTime()
	proposal.VotingEndTime = &blockTime

	if err := ms.k.govKeeper.SetProposal(ctx, proposal); err != nil {
		return nil, errors.Wrapf(err, "error setting proposal")
	}
	// Remove the proposal from the active queue so that x/gov's EndBlocker never
	// tallies or executes it.
	if err := ms.k.govKeeper.ActiveProposalsQueue.Remove(ctx, collections.Join(*origEndTime, proposal.Id)); err != nil {
		return nil, errors.Wrapf(err, "error removing proposal from active proposal queue")
	}
	// Enqueue the deposit and vote cleanup for the EndBlocker.
	if err := ms.k.VetoCleanupQueue.Set(ctx, proposal.Id, msg.BurnDeposit); err != nil {
		return nil, errors.Wrapf(err, "error enqueuing proposal for veto cleanup")
	}

	ms.k.govKeeper.UpdateMinInitialDeposit(ctx, true)
	ms.k.govKeeper.UpdateMinDeposit(ctx, true)

	logger.Info(
		"proposal vetoed",
		"proposal", proposal.Id,
		"authority", msg.Vetoer,
	)

	// Emit event for proposal veto
	ctx.EventManager().EmitEvents(sdk.Events{
		sdk.NewEvent(
			types.EventTypeVetoProposal,
			sdk.NewAttribute(types.AttributeKeyProposalID, fmt.Sprintf("%d", proposal.Id)),
			sdk.NewAttribute(types.AttributeKeySigner, msg.Vetoer),
			sdk.NewAttribute(sdkgovtypes.AttributeKeyProposalResult, types.AttributeValueProposalVetoed),
		),
	})

	return &types.MsgVetoProposalResponse{}, nil
}
