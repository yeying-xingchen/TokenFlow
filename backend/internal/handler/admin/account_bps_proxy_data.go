package admin

import (
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func restoreBPSRequestProxyIDs(item *DataAccount, idsByKey map[string]int64, nodeByKey map[string]string, ambiguous map[string]bool) error {
	if !isBPSRequestProxyAccount(&service.Account{Extra: item.Extra}) {
		if len(item.BPSProxyKeys) > 0 {
			return errors.New("bps_proxy_keys require BPS request proxy mode")
		}
		return nil
	}
	extra := make(map[string]any, len(item.Extra)+1)
	for key, value := range item.Extra {
		extra[key] = value
	}
	if _, supplied := extra[service.ExcelBPSProxyIDsKey]; supplied {
		return errors.New("bps_proxy_keys are required; source numeric proxy IDs are not portable")
	}
	if len(item.BPSProxyKeys) == 0 {
		return errors.New("bps_proxy_keys are required for BPS request proxy mode")
	}
	ids := make([]int64, 0, len(item.BPSProxyKeys))
	seen := make(map[int64]bool, len(item.BPSProxyKeys))
	for _, key := range item.BPSProxyKeys {
		id, ok := idsByKey[key]
		if !ok || ambiguous[key] {
			return errors.New("BPS request proxy identity not found")
		}
		if nodeByKey[key] != "" {
			return errors.New("Mihomo node proxies cannot be imported as portable BPS request proxies")
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	extra[service.ExcelBPSProxyIDsKey] = ids
	item.Extra = extra
	item.BPSProxyKeys = nil
	return nil
}
