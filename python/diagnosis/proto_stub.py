"""
用于在 protobuf 生成代码之前提供兼容的模块占位符
使用 JSON 编解码与 Go 端通信（匹配 Go 端的 JSON codec）
实际使用时通过 protoc 生成:
  python -m grpc_tools.protoc -I../../proto --python_out=. --grpc_python_out=. ../../proto/ultrasound.proto
"""
import sys
import json
from types import ModuleType

import grpc

# --- 序列化基类 ---

class _ProtoBase:
    """支持 JSON 序列化的 protobuf 消息基类"""
    def SerializeToString(self):
        return json.dumps(self.__dict__).encode('utf-8')

    @classmethod
    def FromString(cls, data):
        obj = cls()
        d = json.loads(data.decode('utf-8'))
        for k, v in d.items():
            if hasattr(obj, k):
                setattr(obj, k, v)
        return obj

# --- ultrasound_pb2 消息 ---

class _DiagnosisRequest(_ProtoBase):
    def __init__(self, task_id="", patient_id="", image_path="", model_type="", priority=0, llm_provider=""):
        self.task_id = task_id
        self.patient_id = patient_id
        self.image_path = image_path
        self.model_type = model_type
        self.priority = priority
        self.llm_provider = llm_provider

class _DiagnosisResponse(_ProtoBase):
    def __init__(self, task_id="", accepted=False, message="", queue_position=0):
        self.task_id = task_id
        self.accepted = accepted
        self.message = message
        self.queue_position = queue_position

class _DiagnosisResultRequest(_ProtoBase):
    def __init__(self, task_id=""):
        self.task_id = task_id

class _DiagnosisResultResponse(_ProtoBase):
    def __init__(self, task_id="", status="", model_type="", confidence=0.0, result_json="", detections=None, completed_at=None):
        self.task_id = task_id
        self.status = status
        self.model_type = model_type
        self.confidence = confidence
        self.result_json = result_json
        self.detections = detections or []
        self.completed_at = completed_at

class _BoundingBox(_ProtoBase):
    def __init__(self, x_min=0, y_min=0, x_max=0, y_max=0, label="", confidence=0):
        self.x_min = x_min
        self.y_min = y_min
        self.x_max = x_max
        self.y_max = y_max
        self.label = label
        self.confidence = confidence


pb2 = ModuleType("ultrasound_pb2")
pb2.DiagnosisRequest = _DiagnosisRequest
pb2.DiagnosisResponse = _DiagnosisResponse
pb2.DiagnosisResultRequest = _DiagnosisResultRequest
pb2.DiagnosisResultResponse = _DiagnosisResultResponse
pb2.BoundingBox = _BoundingBox
sys.modules["ultrasound_pb2"] = pb2

# --- ultrasound_pb2_grpc ---

class DiagnosisServiceServicer:
    def SubmitDiagnosis(self, request, context): ...
    def GetDiagnosisResult(self, request, context): ...


def _request_deserializer(cls):
    def fn(data):
        return cls.FromString(data)
    return fn

def _response_serializer(obj):
    return obj.SerializeToString()


def add_DiagnosisServiceServicer_to_server(servicer, server):
    """注册 DiagnosisService gRPC handler"""
    rpc_method_handlers = {
        'SubmitDiagnosis': grpc.unary_unary_rpc_method_handler(
            servicer.SubmitDiagnosis,
            request_deserializer=_request_deserializer(_DiagnosisRequest),
            response_serializer=_response_serializer,
        ),
        'GetDiagnosisResult': grpc.unary_unary_rpc_method_handler(
            servicer.GetDiagnosisResult,
            request_deserializer=_request_deserializer(_DiagnosisResultRequest),
            response_serializer=_response_serializer,
        ),
    }
    generic_handler = grpc.method_handlers_generic_handler(
        'ultrasound.DiagnosisService', rpc_method_handlers
    )
    server.add_generic_rpc_handlers((generic_handler,))


grpc_mod = ModuleType("ultrasound_pb2_grpc")
grpc_mod.DiagnosisServiceServicer = DiagnosisServiceServicer
grpc_mod.add_DiagnosisServiceServicer_to_server = add_DiagnosisServiceServicer_to_server
sys.modules["ultrasound_pb2_grpc"] = grpc_mod
