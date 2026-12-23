package service

type openAIModelsReadPolicy uint8

const (
	openAIModelsReadDefault openAIModelsReadPolicy = iota
	openAIModelsReadWhitelist
)
