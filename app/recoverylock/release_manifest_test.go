package recoverylock

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
)

// The committed release manifest (listed.txt, params.json) is read from disk,
// so these tests check it in builds with and without -tags recoverylock_test.

func releaseList(t *testing.T) []byte {
	b, err := os.ReadFile("listed.txt")
	require.NoError(t, err)
	return b
}

func releaseParams(t *testing.T) []byte {
	b, err := os.ReadFile("params.json")
	require.NoError(t, err)
	return b
}

func TestReleaseManifest(t *testing.T) {
	listed := releaseList(t)
	require.Equal(t, 5725, bytes.Count(listed, []byte("\n")))
	require.Equal(t, "ad653663e3b9d4afba1784d1d9f9e8d0e0ac15a75e2787586b205d014e3c680b", fmt.Sprintf("%x", sha256.Sum256(listed)))

	var raw map[string]any
	require.NoError(t, json.Unmarshal(releaseParams(t), &raw))
	require.Equal(t, "atomone-1", raw["chain_id"])
	require.Equal(t, "atone1ng0kmvd2rz7mzh9x6227n8mqc43whn58xnf6e2", raw["recovery_address"])
	require.Equal(t, []any{"atone1mhwea2pnk7td6pt44fwl2r8vx4nhm2dc03mldr"}, raw["fee_payers"])
	require.Equal(t, float64(5725), raw["list_count"])
	require.Equal(t, "ad653663e3b9d4afba1784d1d9f9e8d0e0ac15a75e2787586b205d014e3c680b", raw["list_sha256"])
	require.Equal(t, false, raw["test_values"])

	// Fill the timing values the chain team sets before tagging (example
	// values that pass the release checks) and load the manifest with the
	// release rules.
	example := map[string]int64{
		"activation_height":        10_000_000,
		"estimate_ref_height":      9_900_000,
		"estimate_ref_time":        1_800_000_000,
		"activation_time_estimate": 1_800_500_000,
		"unbonding_seconds":        minReleaseUnbondingSeconds,
	}
	example["expiry_time"] = example["activation_time_estimate"] + 2*example["unbonding_seconds"] + expiryMarginSeconds
	for _, k := range releaseTimingKeys {
		if raw[k] == releasePlaceholder {
			raw[k] = example[k]
		}
	}
	filled, err := json.Marshal(raw)
	require.NoError(t, err)

	ac := addresscodec.NewBech32Codec("atone")
	cfg, p, err := parseConfig(listed, filled, ac, nil, false)
	require.NoError(t, err)
	require.Len(t, cfg.Listed(), 5725)
	require.False(t, p.TestValues)
	require.Equal(t, "atomone-1", p.ChainID)
}
