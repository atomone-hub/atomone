package atomone_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	signingv1beta1 "cosmossdk.io/api/cosmos/tx/signing/v1beta1"
	txsigning "cosmossdk.io/x/tx/signing"

	atomonehelpers "github.com/atomone-hub/atomone/app/helpers"
)

func TestSignModeDirectAuxDisabled(t *testing.T) {
	app := atomonehelpers.Setup(t)
	handler := app.GetTxConfig().SignModeHandler()

	require.ElementsMatch(t, []signingv1beta1.SignMode{
		signingv1beta1.SignMode_SIGN_MODE_DIRECT,
		signingv1beta1.SignMode_SIGN_MODE_LEGACY_AMINO_JSON,
	}, handler.SupportedModes())

	_, err := handler.GetSignBytes(context.Background(), signingv1beta1.SignMode_SIGN_MODE_DIRECT_AUX, txsigning.SignerData{}, txsigning.TxData{})
	require.ErrorContains(t, err, "SIGN_MODE_DIRECT_AUX")
}
