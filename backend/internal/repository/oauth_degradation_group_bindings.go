package repository

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Membership writers share the account lock with the degradation evaluator.
func lockOAuthDegradationGroupBindings(ctx context.Context, exec sqlExecutor, accountID int64, proposed []int64) ([]int64, error) {
	rows, err := exec.QueryContext(ctx, `SELECT COALESCE(extra,'{}'::jsonb), platform, type FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR NO KEY UPDATE`, accountID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, service.ErrAccountNotFound
	}
	var raw []byte
	var platform, kind string
	if err := rows.Scan(&raw, &platform, &kind); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return proposed, nil
}
