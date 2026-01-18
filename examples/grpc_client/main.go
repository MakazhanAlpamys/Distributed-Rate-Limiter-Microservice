package main

import (
	"context"
	"fmt"
	"log"
	"time"

	pb "github.com/example/rate-limiter/api/proto/ratelimiter/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const grpcAddr = "localhost:9090"

func main() {
	// Connect to gRPC server
	conn, err := grpc.Dial(grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	client := pb.NewRateLimiterServiceClient(conn)
	ctx := context.Background()

	fmt.Println("=== Rate Limiter gRPC Client Example ===\n")

	// Example 1: List available algorithms
	fmt.Println("1. List Available Algorithms")
	fmt.Println("----------------------------")
	algosResp, err := client.ListAlgorithms(ctx, &pb.ListAlgorithmsRequest{})
	if err != nil {
		log.Printf("Error: %v\n", err)
	} else {
		fmt.Printf("Available algorithms: %v\n\n", algosResp.Algorithms)
	}

	// Example 2: Check rate limit
	fmt.Println("2. Check Rate Limit")
	fmt.Println("-------------------")
	checkResp, err := client.Check(ctx, &pb.CheckRequest{
		Key:   "grpc-user:456",
		Limit: 10,
	})
	if err != nil {
		log.Printf("Error: %v\n", err)
	} else {
		fmt.Printf("Allowed: %v\n", checkResp.Allowed)
		fmt.Printf("Remaining: %d/%d\n", checkResp.Remaining, checkResp.Limit)
		fmt.Printf("Algorithm: %s\n", checkResp.Algorithm)
		fmt.Printf("Reset At: %v\n\n", time.Unix(checkResp.ResetAt, 0))
	}

	// Example 3: Using different algorithms
	fmt.Println("3. Different Algorithms")
	fmt.Println("-----------------------")
	algorithms := []string{"token_bucket", "sliding_window", "fixed_window"}
	for _, algo := range algorithms {
		resp, err := client.Check(ctx, &pb.CheckRequest{
			Key:       "grpc-algo-test",
			Algorithm: algo,
			Limit:     5,
		})
		if err != nil {
			fmt.Printf("%s: Error - %v\n", algo, err)
		} else {
			fmt.Printf("%s: Allowed=%v, Remaining=%d\n", algo, resp.Allowed, resp.Remaining)
		}
	}
	fmt.Println()

	// Example 4: Get status
	fmt.Println("4. Get Rate Limit Status")
	fmt.Println("------------------------")
	statusResp, err := client.GetStatus(ctx, &pb.GetStatusRequest{
		Key: "grpc-user:456",
	})
	if err != nil {
		log.Printf("Error: %v\n", err)
	} else {
		fmt.Printf("Key: %s\n", statusResp.Key)
		fmt.Printf("Algorithm: %s\n", statusResp.Algorithm)
		fmt.Printf("Used: %d/%d\n", statusResp.Used, statusResp.Limit)
		fmt.Printf("Remaining: %d\n\n", statusResp.Remaining)
	}

	// Example 5: Burst requests
	fmt.Println("5. Burst Requests")
	fmt.Println("-----------------")
	for i := 0; i < 12; i++ {
		resp, err := client.Check(ctx, &pb.CheckRequest{
			Key:   "grpc-burst-test",
			Limit: 5,
		})
		if err != nil {
			fmt.Printf("Request %d: Error - %v\n", i+1, err)
		} else {
			if resp.Allowed {
				fmt.Printf("Request %d: Allowed (remaining: %d)\n", i+1, resp.Remaining)
			} else {
				fmt.Printf("Request %d: DENIED (retry after: %ds)\n", i+1, resp.RetryAfter)
			}
		}
	}
	fmt.Println()

	// Example 6: Reset
	fmt.Println("6. Reset Rate Limit")
	fmt.Println("-------------------")
	resetResp, err := client.Reset(ctx, &pb.ResetRequest{
		Key: "grpc-burst-test",
	})
	if err != nil {
		log.Printf("Error: %v\n", err)
	} else {
		fmt.Printf("Success: %v, Message: %s\n", resetResp.Success, resetResp.Message)

		// Verify reset worked
		resp, _ := client.Check(ctx, &pb.CheckRequest{
			Key:   "grpc-burst-test",
			Limit: 5,
		})
		fmt.Printf("After reset - Allowed: %v, Remaining: %d\n", resp.Allowed, resp.Remaining)
	}
}
