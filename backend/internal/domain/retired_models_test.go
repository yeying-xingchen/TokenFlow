package domain

import "testing"

func TestIsRetiredPlatformRecognizesDomesticAliases(t *testing.T) {
	for _, platform := range []string{
		"kimi", "Moonshot", "zhipuai", "deepseek", "qwen", "doubao", "hunyuan", "spark",
	} {
		if !IsRetiredPlatform(platform) {
			t.Fatalf("expected retired platform %q", platform)
		}
	}
	for _, platform := range []string{"openai", "anthropic", "ollama_cloud", "command_code", "cline"} {
		if IsRetiredPlatform(platform) {
			t.Fatalf("expected active platform %q", platform)
		}
	}
}

func TestIsRetiredModelForPlatformAllowsOllamaCatalogModels(t *testing.T) {
	if IsRetiredModelForPlatform("ollama_cloud", "qwen3.5:397b") {
		t.Fatal("Ollama Cloud must allow its catalog model")
	}
	for _, platform := range []string{"opencode_go", "command_code", "cline", "openai"} {
		if !IsRetiredModelForPlatform(platform, "qwen3.5:397b") {
			t.Fatalf("platform %q must still reject retired domestic model IDs", platform)
		}
	}
}
