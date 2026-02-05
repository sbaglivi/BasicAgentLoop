package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"time"

	pb "github.com/sbaglivi/agent-go-client/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	opts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	serverPort := 3150
	serverAddr := fmt.Sprintf("localhost:%d", serverPort)
	conn, err := grpc.NewClient(serverAddr, opts...)
	if err != nil {
		log.Fatalf("fail to dial: %v", err)
	}
	defer conn.Close()
	client := pb.NewLLMClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	question := pb.Question{Content: "Hey, can you send an email to Mark saying I'll be going to vacation in may?"}
	stream, err := client.GetAnswer(ctx, &question)
	if err != nil {
		panic(err)
	}
	for {
		part, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatalf("client.GetAnswer failed: %v", err)
		}
		fmt.Print(part.Content)
	}

	// Looking for a valid feature
}
