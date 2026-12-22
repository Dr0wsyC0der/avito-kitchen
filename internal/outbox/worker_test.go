package outbox

import (
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestRetry(t *testing.T) {
	for attempt := int32(1); attempt < maxAttempts; attempt++ {
		state, d := retry(attempt)
		base := time.Second << (attempt - 1)
		require.Equal(t, "pending", state)
		require.GreaterOrEqual(t, d, base)
		require.Less(t, d, base+base/2)
	}
	state, d := retry(maxAttempts)
	require.Equal(t, "dead", state)
	require.Zero(t, d)
}
