package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding"

	pb "ultrasound-platform/proto/pb"
)

// GRPCDiagnosisClient 通过 gRPC 调用 Python AI 诊断服务
type GRPCDiagnosisClient struct {
	conn   *grpc.ClientConn
	client pb.DiagnosisServiceClient
}

func NewGRPCDiagnosisClient(addr string) (*GRPCDiagnosisClient, error) {
	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(encoding.GetCodec(jsonCodecName))),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to diagnosis service: %w", err)
	}

	return &GRPCDiagnosisClient{
		conn:   conn,
		client: pb.NewDiagnosisServiceClient(conn),
	}, nil
}

func (c *GRPCDiagnosisClient) Diagnose(ctx context.Context, taskID, imagePath, modelType, llmProvider string) (*DiagnosisResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	resp, err := c.client.SubmitDiagnosis(ctx, &pb.DiagnosisRequest{
		TaskId:      taskID,
		ImagePath:   imagePath,
		ModelType:   modelType,
		Priority:    5,
		LlmProvider: llmProvider,
	})
	if err != nil {
		return nil, fmt.Errorf("gRPC diagnosis failed: %w", err)
	}

	if !resp.Accepted {
		return nil, fmt.Errorf("diagnosis rejected: %s", resp.Message)
	}

	// 轮询结果
	for i := 0; i < 120; i++ {
		time.Sleep(500 * time.Millisecond)

		result, err := c.client.GetDiagnosisResult(ctx, &pb.DiagnosisResultRequest{
			TaskId: taskID,
		})
		if err != nil {
			continue
		}

		if result.Status == "COMPLETED" {
			detections := make([]Detection, 0, len(result.Detections))
			for _, d := range result.Detections {
				detections = append(detections, Detection{
					XMin:       float64(d.XMin),
					YMin:       float64(d.YMin),
					XMax:       float64(d.XMax),
					YMax:       float64(d.YMax),
					Label:      d.Label,
					Confidence: float64(d.Confidence),
				})
			}

			extra := make(map[string]interface{})
			if result.ResultJson != "" {
				var payload map[string]interface{}
				if err := json.Unmarshal([]byte(result.ResultJson), &payload); err == nil {
					if rawExtra, ok := payload["extra"]; ok {
						if m, ok := rawExtra.(map[string]interface{}); ok {
							extra = m
						}
					}
				}
			}

			return &DiagnosisResult{
				Confidence: float64(result.Confidence),
				Detections: detections,
				Extra:      extra,
			}, nil
		}

		if result.Status == "FAILED" {
			return nil, fmt.Errorf("diagnosis failed on server")
		}
	}

	return nil, fmt.Errorf("diagnosis timeout")
}

func (c *GRPCDiagnosisClient) Close() {
	if c.conn != nil {
		c.conn.Close()
	}
	log.Println("[DiagnosisClient] Connection closed")
}
