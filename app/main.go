package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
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
	message := []openai.ChatCompletionMessageParamUnion{
		{
			OfUser: &openai.ChatCompletionUserMessageParam{
				Content: openai.ChatCompletionUserMessageParamContentUnion{
					OfString: openai.String(prompt),
				},
			},
		},
	}
	for {

		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model:    "anthropic/claude-haiku-4.5",
				Messages: message,
				Tools: []openai.ChatCompletionToolUnionParam{
					openai.ChatCompletionFunctionTool(
						openai.FunctionDefinitionParam{
							Name:        "Read",
							Description: openai.String("Read and return the contents of a file"),
							Parameters: openai.FunctionParameters{
								"type": "object",
								"properties": map[string]any{
									"file_path": map[string]any{
										"type":        "string",
										"description": "The path to the file to read",
									},
								},
								"required": []string{"file_path"},
							},
						}),
					openai.ChatCompletionFunctionTool(
						openai.FunctionDefinitionParam{
							Name:        "Write",
							Description: openai.String("Write content to a file"),
							Parameters: openai.FunctionParameters{
								"type": "object",
								"properties": map[string]any{
									"file_path": map[string]any{
										"type":        "string",
										"description": "The path to the file to write",
									},
									"content": map[string]any{
										"type":        "string",
										"description": "The content to write to the file",
									},
								},
								"required": []string{"file_path", "content"},
							},
						}),
					openai.ChatCompletionFunctionTool(
						openai.FunctionDefinitionParam{
							Name:        "Bash",
							Description: openai.String("Execute a shell command"),
							Parameters: openai.FunctionParameters{
								"type": "object",
								"properties": map[string]any{
									"command": map[string]any{
										"type":        "string",
										"description": "The command to execute",
									},
								},
								"required": []string{"command"},
							},
						}),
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

		// You can use print statements as follows for debugging, they'll be visible when running tests.
		fmt.Fprintln(os.Stderr, "Logs from your program will appear here!")

		// TODO: Uncomment the line below to pass the first stage

		message = append(message, resp.Choices[0].Message.ToParam())
		if resp.Choices[0].Message.ToolCalls != nil {
			for _, toolCall := range resp.Choices[0].Message.ToolCalls {
				if toolCall.Type == "function" {
					if toolCall.Function.Name == "Read" {

						type argStruct struct {
							FilePath string `json:"file_path"`
						}
						var args argStruct
						err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args)
						if err != nil {
							fmt.Fprintf(os.Stderr, "error: %v\n", err)
							os.Exit(1)
						}
						content, err := os.ReadFile(args.FilePath)
						if err != nil {
							fmt.Fprintf(os.Stderr, "error: %v\n", err)
							os.Exit(1)
						}
						message = append(message, openai.ChatCompletionMessageParamUnion{
							OfTool: &openai.ChatCompletionToolMessageParam{
								ToolCallID: toolCall.ID,
								Content: openai.ChatCompletionToolMessageParamContentUnion{
									OfString: openai.String(string(content)),
								},
							},
						})
					} else if toolCall.Function.Name == "Write" {
						type argStruct struct {
							FilePath string `json:"file_path"`
							Content  string `json:"content"`
						}
						var args argStruct
						err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args)
						if err != nil {
							fmt.Fprintf(os.Stderr, "error: %v\n", err)
							os.Exit(1)
						}
						err = os.WriteFile(args.FilePath, []byte(args.Content), 0644)
						if err != nil {
							fmt.Fprintf(os.Stderr, "error: %v\n", err)
							os.Exit(1)

						}
						message = append(message, openai.ChatCompletionMessageParamUnion{
							OfTool: &openai.ChatCompletionToolMessageParam{
								ToolCallID: toolCall.ID,
								Content: openai.ChatCompletionToolMessageParamContentUnion{
									OfString: openai.String(string("Successfully wrote to file " + args.FilePath)),
								},
							},
						})

					} else if toolCall.Function.Name == "Bash" {
						type argStruct struct {
							Command string `json:"command"`
						}
						var args argStruct
						err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args)
						if err != nil {
							fmt.Fprintf(os.Stderr, "error: %v\n", err)
							os.Exit(1)
						}
						parts := strings.Split(args.Command, " ")
						cmdOutput, err := exec.Command(parts[0], parts[1:]...).Output()
						if err != nil {
							fmt.Fprintf(os.Stderr, "error: %v\n", err)
							os.Exit(1)

						}
						message = append(message, openai.ChatCompletionMessageParamUnion{
							OfTool: &openai.ChatCompletionToolMessageParam{
								ToolCallID: toolCall.ID,
								Content: openai.ChatCompletionToolMessageParamContentUnion{
									OfString: openai.String(string(cmdOutput)),
								},
							},
						})

					}
				}
			}
		} else {
			fmt.Print(resp.Choices[0].Message.Content)
			break
		}
	}
}
