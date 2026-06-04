package tools

import "github.com/openai/openai-go/v3"

var All = []openai.ChatCompletionToolUnionParam{
	Read,
	Write,
	Bash,
}
