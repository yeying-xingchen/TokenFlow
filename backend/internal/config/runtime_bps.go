package config

type RuntimeConfig struct {
	ImageRelayOwnerOrigin string `mapstructure:"image_relay_owner_origin"`
}

func (c *Config) validateRuntime() error {
	return ValidateImageRelayOwnerOrigin(c.Runtime.ImageRelayOwnerOrigin)
}
