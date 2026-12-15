//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProviderProfile_RetiredPlatformsHaveNoEndpoints(t *testing.T) {
	t.Parallel()

	for _, platform := range []string{PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax} {
		t.Run(platform, func(t *testing.T) {
			require.Nil(t, LookupProviderProfile(platform))
			require.False(t, IsMultiProtocolAPIKeyProvider(platform))
			for _, mode := range []string{"", AccountModeCoding, AccountModePayG} {
				account := &Account{Platform: platform, Type: AccountTypeAPIKey, Credentials: map[string]any{
					"api_key": "sk-test", "account_mode": mode, "api_protocol": APIProtocolAdaptive,
					"base_url": "https://relay.example.com",
					"api_base_urls": map[string]any{
						APIProtocolChatCompletions: "https://chat.example.com",
						APIProtocolAnthropic:       "https://anthropic.example.com",
						APIProtocolResponses:       "https://responses.example.com",
					},
				}}
				require.False(t, account.RoutesProtocolByInbound())
				require.False(t, account.routesByModel())
				require.Empty(t, account.GetOpenAIBaseURL())
				require.Empty(t, account.GetAnthropicProtocolBaseURL())
				require.Empty(t, account.GetOpenAIFormatBaseURL())
				require.Empty(t, account.GetOpenAIProtocolAPIKey())
				for _, protocol := range []string{APIProtocolChatCompletions, APIProtocolResponses, APIProtocolAnthropic} {
					require.Empty(t, account.GetCNProtocolBaseURL(protocol), mode+"/"+protocol)
				}
			}
		})
	}
}

func TestProviderProfile_DefaultBaseURLsByMode(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		platform, mode, chat, anthropic, responses string
	}{
		{PlatformOpenCodeGo, "", DefaultOpenCodeGoBaseURL, DefaultOpenCodeGoAnthropicBaseURL, DefaultOpenCodeGoBaseURL},
		{PlatformOpenCodeGo, AccountModeGo, DefaultOpenCodeGoBaseURL, DefaultOpenCodeGoAnthropicBaseURL, DefaultOpenCodeGoBaseURL},
		{PlatformOpenCodeGo, " zen ", DefaultOpenCodeZenBaseURL, DefaultOpenCodeZenAnthropicBaseURL, DefaultOpenCodeZenBaseURL},
		{PlatformOpenCodeGo, "unknown", DefaultOpenCodeGoBaseURL, DefaultOpenCodeGoAnthropicBaseURL, DefaultOpenCodeGoBaseURL},
		{PlatformCommandCode, AccountModePayG, DefaultCommandCodeBaseURL, DefaultCommandCodeAnthropicBaseURL, DefaultCommandCodeBaseURL},
		{PlatformOllamaCloud, AccountModeOllamaLegacy, DefaultOllamaCloudBaseURL, DefaultOllamaCloudAnthropicBaseURL, DefaultOllamaCloudBaseURL},
		{PlatformOllamaCloud, AccountModeOllamaCredits, DefaultOllamaCloudBaseURL, DefaultOllamaCloudAnthropicBaseURL, DefaultOllamaCloudBaseURL},
		{PlatformCline, AccountModePayG, DefaultClineBaseURL, "", ""},
	} {
		t.Run(tc.platform+"/"+tc.mode, func(t *testing.T) {
			account := &Account{Platform: tc.platform, Type: AccountTypeAPIKey, Credentials: map[string]any{
				"account_mode": tc.mode, "api_protocol": APIProtocolChatCompletions,
			}}
			require.Equal(t, tc.chat, account.GetOpenAIBaseURL())
			account.Credentials["api_protocol"] = APIProtocolAnthropic
			require.Equal(t, tc.anthropic, account.GetAnthropicProtocolBaseURL())
			require.Equal(t, tc.chat, account.GetOpenAIFormatBaseURL())
			account.Credentials["api_protocol"] = APIProtocolAdaptive
			require.Equal(t, tc.chat, account.GetCNProtocolBaseURL(APIProtocolChatCompletions))
			require.Equal(t, tc.anthropic, account.GetCNProtocolBaseURL(APIProtocolAnthropic))
			require.Equal(t, tc.responses, account.GetCNProtocolBaseURL(APIProtocolResponses))
			require.Empty(t, account.GetCNProtocolBaseURL("unknown"))
		})
	}
}

func TestProviderProfile_ProfilesMatchMultiProtocolPlatforms(t *testing.T) {
	t.Parallel()

	for _, platform := range []string{
		PlatformAnthropic, PlatformOpenAI, PlatformGemini, PlatformAntigravity, PlatformGrok,
		PlatformOpenCodeGo, PlatformCommandCode, PlatformOllamaCloud, PlatformCline, PlatformComposite, "",
	} {
		want := platform == PlatformOpenCodeGo || platform == PlatformCommandCode || platform == PlatformOllamaCloud || platform == PlatformCline
		require.Equal(t, want, IsMultiProtocolAPIKeyProvider(platform), platform)
		require.Equal(t, want, LookupProviderProfile(platform) != nil, platform)
	}

	for platform, profile := range providerProfiles {
		require.Equal(t, platform, profile.Platform)
		_, ok := profile.Modes[profile.DefaultMode]
		require.True(t, ok, "%s default mode %q must be registered", platform, profile.DefaultMode)
	}
}

func TestProviderProfile_NativeResponsesByPlatform(t *testing.T) {
	t.Parallel()

	modes := []string{"", AccountModePayG, AccountModeCoding, AccountModeZen, AccountModeGo, "unknown"}
	for _, platform := range []string{PlatformOpenAI, PlatformGrok, PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax, PlatformOpenCodeGo, PlatformCommandCode, PlatformOllamaCloud, PlatformCline} {
		want := platform == PlatformOpenCodeGo || platform == PlatformCommandCode || platform == PlatformOllamaCloud
		for _, mode := range modes {
			account := &Account{Platform: platform, Type: AccountTypeAPIKey, Credentials: map[string]any{"account_mode": mode}}
			require.Equal(t, want, account.SupportsNativeCNResponses(), platform+"/"+mode)
		}
	}
	require.False(t, (*Account)(nil).SupportsNativeCNResponses())
}

func TestProviderProfile_BaseURLKeysAreNativeProtocols(t *testing.T) {
	t.Parallel()

	for platform, profile := range providerProfiles {
		for mode, endpoints := range profile.Modes {
			require.NotEmpty(t, endpoints.BaseURLs[APIProtocolChatCompletions], "%s/%s must have a chat_completions base", platform, mode)
			for protocol, baseURL := range endpoints.BaseURLs {
				require.True(t, isNativeUpstreamProtocol(protocol), "%s/%s has unknown protocol key %q", platform, mode, protocol)
				require.NotEmpty(t, baseURL, "%s/%s/%s", platform, mode, protocol)
			}
		}
	}
}

func TestProviderProfile_ResponsesPathUsesStandardVersionedEndpoint(t *testing.T) {
	t.Parallel()

	for _, platform := range []string{PlatformOpenAI, PlatformGrok, PlatformOpenCodeGo, PlatformCommandCode, PlatformOllamaCloud} {
		for _, base := range []string{"https://relay.example.com", "https://relay.example.com/v1", DefaultOpenCodeGoBaseURL} {
			require.Equal(t, buildOpenAIResponsesURL(base), buildOpenAIResponsesURLForPlatform(platform, base), platform+" "+base)
		}
	}
}

func TestProviderProfile_OpenCodeProtocolRulesByMode(t *testing.T) {
	t.Parallel()

	openCode := LookupProviderProfile(PlatformOpenCodeGo)
	require.Equal(t, DefaultOpenCodeGoProtocolRules(), openCode.Endpoints(AccountModeGo).ProtocolRules)
	require.Equal(t, DefaultOpenCodeGoProtocolRules(), openCode.Endpoints("").ProtocolRules)
	require.Equal(t, DefaultOpenCodeZenProtocolRules(), openCode.Endpoints(AccountModeZen).ProtocolRules)
	require.Empty(t, LookupProviderProfile(PlatformOllamaCloud).Endpoints(AccountModeOllamaLegacy).ProtocolRules)
}
