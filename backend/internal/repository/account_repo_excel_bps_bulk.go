package repository

import "github.com/Wei-Shaw/sub2api/internal/service"

func applyExcelBPSBulkRemovalKeys(expression string, extra map[string]any) string {
	keys := excelBPSBulkRemovalKeys(extra)
	if len(keys) == 0 {
		return expression
	}
	_, autoMoveFalse := extra[service.ExcelBPSAutoMoveOn403Key].(bool)
	if enabled, exists := extra["openai_excel_bps"].(bool); (exists && !enabled) || (autoMoveFalse && !extra[service.ExcelBPSAutoMoveOn403Key].(bool)) {
		expression = "(" + expression + ")"
		for _, key := range keys {
			expression += " - '" + key + "'"
		}
		return expression
	}
	for _, key := range keys {
		expression = "(" + expression + ") - '" + key + "'"
	}
	return expression
}

func excelBPSBulkRemovalKeys(extra map[string]any) []string {
	if enabled, exists := extra["openai_excel_bps"].(bool); exists && !enabled {
		return []string{
			"openai_excel_bps",
			"openai_excel_bps_models",
			"openai_excel_bps_cache_creation_as_input",
			"openai_excel_bps_auto_disable_on_403",
			service.ExcelBPSAutoRecoverOn403Key,
			service.ExcelBPSAutoMoveOn403Key,
			service.ExcelBPS403TargetGroupIDKey,
			"openai_excel_bps_mihomo",
		}
	}
	removed := make([]string, 0, 6)
	if enabled, exists := extra["openai_excel_bps"].(bool); exists && enabled {
		removed = append(removed, service.ExcelBPS403DisabledAtKey, service.ExcelBPS403LastProbeAtKey)
	}
	if value, exists := extra["openai_excel_bps_models"]; exists && value == nil {
		removed = append(removed, "openai_excel_bps_models")
	}
	for _, key := range []string{
		"openai_excel_bps_cache_creation_as_input",
		"openai_excel_bps_auto_disable_on_403",
		service.ExcelBPSAutoRecoverOn403Key,
		service.ExcelBPSIgnoreEncryptedContentKey,
		"openai_excel_bps_mihomo",
	} {
		if value, exists := extra[key].(bool); exists && !value {
			removed = append(removed, key)
		}
	}
	if value, exists := extra[service.ExcelBPSAutoMoveOn403Key].(bool); exists && !value {
		removed = append(removed, service.ExcelBPSAutoMoveOn403Key, service.ExcelBPS403TargetGroupIDKey)
	} else if value, exists := extra[service.ExcelBPS403TargetGroupIDKey]; exists && value == nil {
		removed = append(removed, service.ExcelBPS403TargetGroupIDKey)
	}
	return removed
}
