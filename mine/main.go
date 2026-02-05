package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"log"
	"net"
	"os"
	"strings"

	_ "github.com/joho/godotenv/autoload"
	pb "github.com/sbaglivi/go-agent/proto"
	"google.golang.org/genai"
	"google.golang.org/grpc"
)

type Output struct {
	Output any
}

type ToolCall struct {
	FunctionName string `json:"function_name"`
	Inputs       []any  `json:"inputs"`
}

func handleFunctionCall(tc ToolCall) (string, bool) {
	fname, inputs := tc.FunctionName, tc.Inputs
	fmt.Printf("LLM output: %s %v\n", fname, inputs)
	var result any
	switch fname {
	case "getEmail":
		result = getEmail(inputs[0].(string))
	case "sendEmail":
		result = sendEmail(inputs[0].(string), inputs[1].(string), inputs[2].(string))
		if result != nil {
			result = result.(error).Error()
		}
	case "notifyUser":
		result = notifyUser(inputs[0].(string), int(inputs[1].(float64)))
	case "endTask":
		endTask()
		return "", true
	default:
		panic(fmt.Sprintf("invalid fname: %s\n", fname))
	}
	serialized, err := json.Marshal(Output{result})
	if err != nil {
		panic(err)
	}
	return string(serialized), false
}

func createChat(ctx context.Context) *genai.Chat {
	client, err := genai.NewClient(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}

	sysPrompt, err := os.ReadFile("./prompt.txt")
	if err != nil {
		panic(err)
	}

	config := &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText(string(sysPrompt), ""), // defaults to genai.RoleUser
	}

	chat, err := client.Chats.Create(ctx, "gemini-2.5-flash-lite", config, nil)
	if err != nil {
		panic(err)
	}
	return chat
}

func isRetryable(err error) bool {
	return false
}

func sendMessage(ctx context.Context, chat *genai.Chat, message string) iter.Seq2[*genai.GenerateContentResponse, error] {
	return chat.SendMessageStream(ctx, genai.Part{Text: message})
}

type Result struct {
	reasoning string
	toolCall  ToolCall
}

type LLMServer struct {
	pb.UnimplementedLLMServer
}

func (server *LLMServer) GetAnswer(question *pb.Question, stream grpc.ServerStreamingServer[pb.AnswerPart]) error {
	return generateAnswer(question.Content, stream)
}

func startRPCServer() {
	port := 3150
	lis, err := net.Listen("tcp", fmt.Sprintf("localhost:%d", port))
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}
	var opts []grpc.ServerOption
	grpcServer := grpc.NewServer(opts...)
	server := LLMServer{}
	pb.RegisterLLMServer(grpcServer, &server)
	fmt.Printf("listening on port %d\n", port)
	grpcServer.Serve(lis)
}

type sendError struct{ error }

func parseResponse(stream iter.Seq2[*genai.GenerateContentResponse, error], outStream grpc.ServerStreamingServer[pb.AnswerPart]) (*Result, error) {
	sep := "```json"
	reasoning := ""
	jsonChunk := ""
	reasoningDone := false
	for chunk, err := range stream {
		if err != nil {
			return nil, errors.New("response stream was interrupted by error: " + err.Error())
		}
		if len(chunk.Candidates) == 0 || len(chunk.Candidates[0].Content.Parts) == 0 {
			continue
		}
		part := chunk.Candidates[0].Content.Parts[0].Text
		if reasoningDone {
			jsonChunk += part
			continue
		}

		prevLen := len(reasoning)
		reasoning += part
		parts := strings.Split(reasoning, sep)
		if len(parts) > 2 {
			return nil, errors.New("found more than 1 ```json tag in the response")
		}

		if len(parts) == 1 {
			match := 0
			// part could actually contain anything up to ```jso and not be split
			for i := len(sep); i > 0; i -= 1 {
				// trying to match any portion of the separator
				suffix := sep[:i]
				if strings.HasSuffix(part, suffix) {
					match = i
					break
				}
			}
			send := pb.AnswerPart{Content: part[:len(part)-match]}
			err := outStream.Send(&send)
			if err != nil {
				return nil, sendError{err}
			}
			// fmt.Print(part[:len(part)-match])
		} else {
			reasoning, jsonChunk = parts[0], parts[1]
			if prevLen < len(reasoning) {
				send := pb.AnswerPart{Content: reasoning[prevLen:]}
				err := outStream.Send(&send)
				if err != nil {
					return nil, sendError{err}
				}
				// fmt.Print(reasoning[prevLen:])
			}
			reasoningDone = true
		}
	}
	jsonChunk = strings.ReplaceAll(jsonChunk, "```", "")
	var toolCall ToolCall
	err := json.Unmarshal([]byte(jsonChunk), &toolCall)
	if err != nil {
		jsonError := fmt.Sprintf("received malformatted json: %s\n%s", err.Error(), jsonChunk)
		fmt.Println(jsonError)
		return nil, errors.New(jsonError)
	}
	result := Result{strings.TrimSpace(reasoning), toolCall}
	return &result, nil
}

// question := "Hi, could you text mark that I will be late for dinner tonight?"
func generateAnswer(question string, outStream grpc.ServerStreamingServer[pb.AnswerPart]) error {

	// use context from stream
	ctx := outStream.Context()
	chat := createChat(ctx)
	maxTurns := 10
	message := question

	for range maxTurns {
		stream := sendMessage(ctx, chat, message)
		response, err := parseResponse(stream, outStream)
		if err != nil {
			if se, ok := err.(sendError); ok {
				return se
			}
			message = err.Error()
			continue
		}
		serialized, done := handleFunctionCall(response.toolCall)
		if done {
			return nil
		}
		fmt.Println(serialized)
		message = string(serialized)
	}
	return errors.New("failed to generate response within maxturns")
}

func main() {
	startRPCServer()
}
