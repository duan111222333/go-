package device

import (
	"context"
	"io"
	"log"

	pb "ultrasound-platform/proto/pb"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// GRPCServer gRPC 设备服务实现
type GRPCServer struct {
	pb.UnimplementedDeviceServiceServer
	agent *DeviceAgent
}

func NewGRPCServer(agent *DeviceAgent) *GRPCServer {
	return &GRPCServer{agent: agent}
}

// StreamFrames 流式接收超声影像帧
func (s *GRPCServer) StreamFrames(stream pb.DeviceService_StreamFramesServer) error {
	sessionID := uuid.New().String()
	frameCount := 0

	for {
		frame, err := stream.Recv()
		if err == io.EOF {
			log.Printf("[gRPC] Stream completed: %d frames received for session %s", frameCount, sessionID)
			return stream.SendAndClose(&pb.StreamAck{
				Success:        true,
				FramesReceived: int32(frameCount),
				SessionId:      sessionID,
			})
		}
		if err != nil {
			return status.Errorf(codes.Internal, "failed to receive frame: %v", err)
		}

		frameData := &FrameData{
			DeviceID:   frame.DeviceId,
			PatientID:  frame.PatientId,
			SessionID:  sessionID,
			FrameIndex: int(frame.FrameIndex),
			Data:       frame.FrameData,
			Format:     frame.Format,
			Timestamp:  frame.Timestamp.AsTime(),
		}

		if err := s.agent.ReceiveFrame(frameData); err != nil {
			log.Printf("[gRPC] Warning: %v", err)
		}
		frameCount++
	}
}

// GetDeviceStatus 获取设备状态
func (s *GRPCServer) GetDeviceStatus(_ context.Context, req *pb.DeviceStatusRequest) (*pb.DeviceStatusResponse, error) {
	conn, err := s.agent.GetDeviceStatus(req.DeviceId)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "device not found: %v", err)
	}

	return &pb.DeviceStatusResponse{
		DeviceId: conn.DeviceID,
		Status:   conn.Status,
		ActiveSessions: func() int32 {
			if conn.SessionID != "" {
				return 1
			}
			return 0
		}(),
		LastHeartbeat: timestamppb.New(conn.LastHeartbeat),
	}, nil
}

// RegisterDevice 注册设备
func (s *GRPCServer) RegisterDevice(_ context.Context, req *pb.RegisterDeviceRequest) (*pb.RegisterDeviceResponse, error) {
	deviceID, err := s.agent.RegisterDevice(
		req.DeviceName,
		req.DeviceType,
		req.SerialNumber,
		req.FirmwareVersion,
	)
	if err != nil {
		return &pb.RegisterDeviceResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	return &pb.RegisterDeviceResponse{
		DeviceId: deviceID,
		Success:  true,
		Message:  "Device registered successfully",
	}, nil
}
