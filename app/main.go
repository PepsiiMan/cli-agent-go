package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

func main() {
	var prompt string
	flag.StringVar(&prompt, "p", "", "Prompt to send to LLM")
	flag.Parse()

	if prompt == "" {
		panic("Prompt must not be empty")
	}

	apiKey := os.Getenv("OPENROUTER_API_KEY")
	baseUrl := os.Getenv("OPENROUTER_BASE_URL")
	if baseUrl == "" {
		baseUrl = "https://openrouter.ai/api/v1"
	}

	if apiKey == "" {
		panic("Env variable OPENROUTER_API_KEY not found")
	}

	client := openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(baseUrl))

	messages := []openai.ChatCompletionMessageParamUnion{
		{
			OfUser: &openai.ChatCompletionUserMessageParam{
				Content: openai.ChatCompletionUserMessageParamContentUnion{
					OfString: openai.String(prompt),
				},
			},
		},
	}

	for {
		resp, err := client.Chat.Completions.New(
			context.Background(),
			openai.ChatCompletionNewParams{
				Model:    "anthropic/claude-haiku-4.5",
				Messages: messages,
				Tools: []openai.ChatCompletionToolUnionParam{
					{
						OfFunction: &openai.ChatCompletionFunctionToolParam{
							Function: shared.FunctionDefinitionParam{
								Name:        "Read",
								Description: openai.String("Read and return the contents of a file"),
								Parameters: map[string]any{
									"type": "object",
									"properties": map[string]any{
										"file_path": map[string]any{
											"type":        "string",
											"description": "The path to the file to read",
										},
									},
									"required": []string{"file_path"},
								},
							},
						},
					},
					{
						OfFunction: &openai.ChatCompletionFunctionToolParam{
							Function: shared.FunctionDefinitionParam{
								Name:        "Write",
								Description: openai.String("Write content to a file"),
								Parameters: map[string]any{
									"type":     "object",
									"required": []string{"file_path", "content"},
									"properties": map[string]any{
										"file_path": map[string]any{
											"type":        "string",
											"description": "The path of the file to write to",
										},
										"content": map[string]any{
											"type":        "string",
											"description": "The content to write to the file",
										},
									},
								},
							},
						},
					},
					{
						OfFunction: &openai.ChatCompletionFunctionToolParam{
							Function: shared.FunctionDefinitionParam{
								Name:        "Bash",
								Description: openai.String("Execute a shell command"),
								Parameters: map[string]any{
									"type":     "object",
									"required": []string{"command"},
									"properties": map[string]any{
										"command": map[string]any{
											"type":        "string",
											"description": "The command to execute",
										},
									},
								},
							},
						},
					},
				},
			},
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		if len(resp.Choices) == 0 {
			panic("No choices in response")
		}
		messages = append(messages, resp.Choices[0].Message.ToParam())

		// You can use print statements as follows for debugging, they'll be visible when running tests.
		fmt.Fprintln(os.Stderr, "Logs from your program will appear here!")

		if resp.Choices[0].Message.ToolCalls == nil {

			fmt.Print(resp.Choices[0].Message.Content)
			return
		}

		for _, tool := range resp.Choices[0].Message.ToolCalls {
			if tool.Function.Name == "Read" {
				var params map[string]any
				err = json.Unmarshal([]byte(resp.Choices[0].Message.ToolCalls[0].Function.Arguments), &params)
				if err != nil {
					panic("malformed json from chatcompletion response")
				}
				file, err := os.Open(params["file_path"].(string))
				if err != nil {
					panic("error reading file")
				}
				content, err := io.ReadAll(file)
				if err != nil {
					panic("error reading file")
				}
				messages = append(messages,
					openai.ChatCompletionMessageParamUnion{
						OfTool: &openai.ChatCompletionToolMessageParam{
							Role:       "tool",
							ToolCallID: tool.ID,
							Content: openai.ChatCompletionToolMessageParamContentUnion{
								OfString: openai.String(string(content)),
							},
						},
					},
				)
			} else if tool.Function.Name == "Write" {
				var params map[string]any
				err = json.Unmarshal([]byte(resp.Choices[0].Message.ToolCalls[0].Function.Arguments), &params)
				if err != nil {
					panic("malformed json from chatcompletion response")
				}
				path := params["file_path"].(string)
				content := params["content"].(string)
				file, err := os.Open(path)
				if err != nil {
					if os.IsNotExist(err) {
						file, err = os.Create(path)
						if err != nil {
							panic("error creating file")
						}
					} else {
						panic("error reading file")
					}
				}
				_, err = file.WriteString(content)
				if err != nil {
					panic("error writing to file")
				}
				messages = append(messages,
					openai.ChatCompletionMessageParamUnion{
						OfTool: &openai.ChatCompletionToolMessageParam{
							Role:       "tool",
							ToolCallID: tool.ID,
							Content: openai.ChatCompletionToolMessageParamContentUnion{
								OfString: openai.String(string(content)),
							},
						},
					},
				)
			} else if tool.Function.Name == "Bash" {
				var params map[string]any
				err = json.Unmarshal([]byte(resp.Choices[0].Message.ToolCalls[0].Function.Arguments), &params)
				if err != nil {
					panic("malformed json from chatcompletion response")
				}
				command := params["command"].(string)
				cmd := exec.Command("sh", "-c", command)
				output, err := cmd.CombinedOutput()
				if err != nil {
					panic("error in command output")
				}

				messages = append(messages,
					openai.ChatCompletionMessageParamUnion{
						OfTool: &openai.ChatCompletionToolMessageParam{
							Role:       "tool",
							ToolCallID: tool.ID,
							Content: openai.ChatCompletionToolMessageParamContentUnion{
								OfString: openai.String(string(output)),
							},
						},
					},
				)
			}

		}
	}
}
