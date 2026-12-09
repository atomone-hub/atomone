//go:build !recoverylock_test

package recoverylock

import _ "embed"

// testBuild is false in every build without -tags recoverylock_test,
// including release builds. Such builds refuse test values.
const testBuild = false

// listed.txt and params.json hold the release values for atomone-1. Before
// tagging, the chain team replaces every "SET_BEFORE_TAG" in params.json
// (activation_height, expiry_time, activation_time_estimate,
// unbonding_seconds, estimate_ref_height, estimate_ref_time); until then a
// build without -tags recoverylock_test refuses to start.
//
//go:embed listed.txt
var listedFile []byte

//go:embed params.json
var paramsFile []byte
